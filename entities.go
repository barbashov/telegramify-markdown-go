package telegramify

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// MessageEntity describes a formatted range within one EntityChunk.
// Both Offset and Length count UTF-16 code units.
type MessageEntity struct {
	Type          string `json:"type"`
	Offset        int    `json:"offset"`
	Length        int    `json:"length"`
	URL           string `json:"url,omitempty"`
	Language      string `json:"language,omitempty"`
	CustomEmojiID string `json:"custom_emoji_id,omitempty"`
}

// EntityChunk supplies the text and entities fields of sendMessage.
// Omit parse_mode when sending it.
type EntityChunk struct {
	Text     string          `json:"text"`
	Entities []MessageEntity `json:"entities,omitempty"`
}

// RenderEntities converts Markdown to plain text with explicit formatting.
// Limits follow RenderChunks. Each chunk has its own zero-based offsets.
func RenderEntities(markdown string, limit int, opts ...Option) []EntityChunk {
	r, doc := parseMarkdown(markdown, opts)
	w := entityWriter{cfg: r.cfg, limit: messageLimit(limit), sourceLen: len(markdown)}
	w.blocks(r.richBlocks(doc), 0, nil)
	w.flush()
	return w.chunks
}

type entityWriter struct {
	cfg              *config
	limit, sourceLen int
	chunks           []EntityChunk
	text             strings.Builder
	units            int
	entities         []MessageEntity
	open             []int // indices in entities, outermost first
}

func (w *entityWriter) flush() {
	if strings.TrimSpace(w.text.String()) != "" {
		w.chunks = append(w.chunks, EntityChunk{Text: w.text.String(), Entities: w.entities})
	}
	w.text.Reset()
	w.units = 0
	w.entities = nil
	w.open = w.open[:0]
}

// Extend only the common prefix of the previous and current style stacks.
// Reopening the rest prevents crossing ranges. A flush resets all ranges.
func (w *entityWriter) add(s string, width int, styles []MessageEntity) {
	if width == 0 {
		return
	}
	keep := 0
	for keep < len(w.open) && keep < len(styles) {
		prev := &w.entities[w.open[keep]]
		style := styles[keep]
		style.Offset, style.Length = prev.Offset, prev.Length
		if style != *prev || style.Type == "custom_emoji" {
			break
		}
		prev.Length += width
		keep++
	}
	w.open = w.open[:keep]
	for _, style := range styles[keep:] {
		style.Offset, style.Length = w.units, width
		w.open = append(w.open, len(w.entities))
		w.entities = append(w.entities, style)
	}
	w.text.WriteString(s)
	w.units += width
}

func (w *entityWriter) write(s string, styles []MessageEntity) {
	start, width := 0, 0
	for i, r := range s {
		n := runeUTF16Len(r)
		if w.units+width > 0 && w.units+width+n > w.limit {
			w.add(s[start:i], width, styles)
			w.flush()
			start, width = i, 0
		}
		width += n
	}
	w.add(s[start:], width, styles)
}

func withStyle(styles []MessageEntity, style MessageEntity) []MessageEntity {
	for _, s := range styles {
		if s.Type == style.Type {
			return styles
		}
	}
	return append(styles, style)
}

func (w *entityWriter) inline(text RichText, styles []MessageEntity) {
	switch t := text.(type) {
	case RichString:
		w.write(string(t), styles)
	case RichSequence:
		for _, part := range t {
			w.inline(part, styles)
		}
	case RichSpan:
		style := MessageEntity{Type: t.Type}
		switch t.Type {
		case "url":
			style.Type, style.URL = "text_link", t.URL
		case "email_address":
			style.Type, style.URL = "text_link", "mailto:"+t.EmailAddress
		case "code":
			// Code cannot overlap emphasis. Keep a linked code label clickable.
			for _, s := range styles {
				if s.Type == "text_link" {
					w.inline(t.Text, styles)
					return
				}
			}
			styles = nil
		case "custom_emoji":
			// Never attach an emoji identifier to a partial fallback glyph.
			width := utf16Len(t.AlternativeText)
			if width > w.limit && utf8.RuneCountInString(t.AlternativeText) > 1 {
				w.write(t.AlternativeText, styles)
				return
			}
			if w.units+width > w.limit {
				w.flush()
			}
			style.CustomEmojiID = t.CustomEmojiID
			w.add(t.AlternativeText, width, append(styles, style))
			return
		}
		w.inline(t.Text, withStyle(styles, style))
	}
}

// A quote covers complete lines. Prefer an incompatible inline entity over
// starting or ending a quote halfway through a paragraph.
func quotable(text RichText) bool {
	switch t := text.(type) {
	case RichSequence:
		for _, part := range t {
			if !quotable(part) {
				return false
			}
		}
	case RichSpan:
		switch t.Type {
		case "url", "email_address", "code", "custom_emoji":
			return false
		}
		return quotable(t.Text)
	}
	return true
}

// Keep a list marker and the first line of its item in the same quote.
func quoteStyles(b RichBlock, styles []MessageEntity) []MessageEntity {
	if len(styles) == 0 || b.Type == "pre" || b.Type == "table" || !quotable(b.Text) {
		return nil
	}
	return styles
}

func (w *entityWriter) blocks(blocks []RichBlock, depth int, styles []MessageEntity) {
	var previous []MessageEntity
	for i, b := range blocks {
		current := quoteStyles(b, styles)
		if i > 0 {
			sep := "\n\n"
			if depth > 0 {
				sep = "\n"
			}
			if len(current) == 0 {
				previous = nil
			}
			w.write(sep, previous)
		}
		previous = current
		switch b.Type {
		case "paragraph":
			w.inline(b.Text, current)
		case "heading":
			if prefix := w.cfg.headingSymbols[b.Size-1]; prefix != "" {
				w.write(prefix+" ", current)
			}
			if b.Size <= 4 {
				current = withStyle(current, MessageEntity{Type: "bold"})
				if b.Size <= 2 {
					current = withStyle(current, MessageEntity{Type: "underline"})
				}
			} else {
				current = withStyle(current, MessageEntity{Type: "italic"})
			}
			w.inline(b.Text, current)
		case "pre":
			w.inline(b.Text, []MessageEntity{{Type: "pre", Language: b.Language}})
		case "divider":
			w.write(w.cfg.horizontalRule, current)
		case "blockquote", "expandable_blockquote":
			if len(current) == 0 {
				current = []MessageEntity{{Type: b.Type}}
			}
			w.blocks(b.Blocks, depth, current)
		case "list":
			w.list(b.Items, depth, current)
		case "table":
			w.write(tableText(plainRows(b.Cells), w.sourceLen), []MessageEntity{{Type: "pre"}})
		}
	}
}

func (w *entityWriter) list(items []RichListItem, depth int, styles []MessageEntity) {
	for j, item := range items {
		if j > 0 {
			w.write("\n", nil)
		}
		marker := w.cfg.unorderedMarker
		if item.Value != nil {
			marker = strconv.Itoa(*item.Value) + "."
		}
		if item.HasCheckbox {
			task := w.cfg.taskTodo
			if item.IsChecked {
				task = w.cfg.taskDone
			}
			if item.Value == nil {
				marker = task
			} else {
				marker += " " + task
			}
		}
		prefix := strings.Repeat("  ", depth) + marker
		current := styles
		if len(item.Blocks) > 0 {
			current = quoteStyles(item.Blocks[0], styles)
			prefix += " "
		}
		w.write(prefix, current)
		w.blocks(item.Blocks, depth+1, styles)
	}
}

func plainRows(cells [][]RichTableCell) [][]string {
	rows := make([][]string, len(cells))
	for j, row := range cells {
		for _, cell := range row {
			rows[j] = append(rows[j], strings.TrimSpace(plainRichText(cell.Text)))
		}
	}
	return rows
}
