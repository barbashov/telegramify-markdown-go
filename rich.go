package telegramify

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// InputRichMessage is the blocks form of the Bot API rich_message parameter.
type InputRichMessage struct {
	Blocks []RichBlock `json:"blocks"`
}

// RichBlock holds the fields of the InputRichBlock variants produced by Markdown.
type RichBlock struct {
	Type     string            `json:"type"`
	Text     RichText          `json:"text,omitempty"`
	Size     int               `json:"size,omitempty"`
	Language string            `json:"language,omitempty"`
	Blocks   []RichBlock       `json:"blocks,omitempty"`
	Items    []RichListItem    `json:"items,omitempty"`
	Cells    [][]RichTableCell `json:"cells,omitempty"`
}

// RichListItem uses Value for ordered lists, including those starting at zero.
type RichListItem struct {
	Blocks      []RichBlock `json:"blocks"`
	HasCheckbox bool        `json:"has_checkbox,omitempty"`
	IsChecked   bool        `json:"is_checked,omitempty"`
	Value       *int        `json:"value,omitempty"`
	Type        string      `json:"type,omitempty"`
}

// RichTableCell preserves the column alignment and formatted cell contents.
type RichTableCell struct {
	Text     RichText `json:"text"`
	IsHeader bool     `json:"is_header,omitempty"`
	Align    string   `json:"align"`
	VAlign   string   `json:"valign"`
}

// RichText encodes as a string, an array, or a tagged formatting object.
type RichText interface{ richText() }

// RichString is a literal fragment without markup.
type RichString string

// RichSequence joins adjacent fragments of rich text.
type RichSequence []RichText

// RichSpan represents an inline style, link, email address, or custom emoji.
type RichSpan struct {
	Type            string   `json:"type"`
	Text            RichText `json:"text,omitempty"`
	URL             string   `json:"url,omitempty"`
	EmailAddress    string   `json:"email_address,omitempty"`
	CustomEmojiID   string   `json:"custom_emoji_id,omitempty"`
	AlternativeText string   `json:"alternative_text,omitempty"`
}

func (RichString) richText()   {}
func (RichSequence) richText() {}
func (RichSpan) richText()     {}

// RenderRichMessage converts Markdown to a single structured message for
// sendRichMessage. Skip sending when len(msg.Blocks) == 0.
func RenderRichMessage(markdown string, opts ...Option) InputRichMessage {
	r, doc := parseMarkdown(markdown, opts)
	return InputRichMessage{Blocks: r.richBlocks(doc)}
}

func (r *renderer) richBlocks(parent ast.Node) []RichBlock {
	blocks := []RichBlock{}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		var block RichBlock
		switch n := child.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			content := r.richInlines(n, false)
			if content == RichString("") {
				continue
			}
			block = RichBlock{Type: "paragraph", Text: content}
		case *ast.Heading:
			block = RichBlock{Type: "heading", Size: n.Level, Text: r.richInlines(n, false)}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			block = RichBlock{Type: "pre", Text: RichString(strings.TrimSuffix(r.linesText(n), "\n"))}
			if fence, ok := n.(*ast.FencedCodeBlock); ok {
				block.Language = string(fence.Language(r.source))
			}
		case *ast.HTMLBlock:
			block = RichBlock{Type: "paragraph", Text: RichString(strings.TrimRight(r.linesText(n), "\n"))}
		case *ast.ThematicBreak:
			block = RichBlock{Type: "divider"}
		case *ast.Blockquote:
			content := r.richBlocks(n)
			if len(content) == 0 {
				continue
			}
			block = RichBlock{Type: "blockquote", Blocks: content}
			if r.cfg.citeExpandable && blockUnits(content) > r.cfg.expandableThreshold {
				block.Type = "expandable_blockquote"
			}
		case *ast.List:
			block = r.richList(n)
		case *east.Table:
			block = r.richTable(n)
		default:
			blocks = append(blocks, r.richBlocks(n)...)
			continue
		}
		blocks = append(blocks, block)
	}
	return blocks
}

func (r *renderer) richList(n *ast.List) RichBlock {
	list := RichBlock{Type: "list"}
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		entry := RichListItem{Blocks: r.richBlocks(item)}
		if n.IsOrdered() {
			value := n.Start + len(list.Items)
			entry.Value, entry.Type = &value, "1"
		}
		if first := item.FirstChild(); first != nil {
			if box, ok := first.FirstChild().(*east.TaskCheckBox); ok {
				entry.HasCheckbox, entry.IsChecked = true, box.IsChecked
			}
		}
		list.Items = append(list.Items, entry)
	}
	return list
}

func (r *renderer) richTable(n *east.Table) RichBlock {
	table := RichBlock{Type: "table"}
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []RichTableCell
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			align := cell.(*east.TableCell).Alignment.String()
			if align == "none" {
				align = "left"
			}
			cells = append(cells, RichTableCell{
				Text: r.richInlines(cell, false), IsHeader: row == n.FirstChild(),
				Align: align, VAlign: "middle",
			})
		}
		table.Cells = append(table.Cells, cells)
	}
	return table
}

func (r *renderer) richInlines(parent ast.Node, inLink bool) RichText {
	var parts RichSequence
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			parts = append(parts, RichString(literal.String()))
			literal.Reset()
		}
	}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		part := r.richInline(child, inLink)
		if s, ok := part.(RichString); ok {
			literal.WriteString(string(s))
		} else if part != nil {
			flush()
			parts = append(parts, part)
		}
	}
	flush()
	switch len(parts) {
	case 0:
		return RichString("")
	case 1:
		return parts[0]
	default:
		return parts
	}
}

func (r *renderer) richInline(node ast.Node, inLink bool) RichText {
	switch n := node.(type) {
	case *ast.Text:
		s := r.textValue(n)
		if inLink {
			s = strings.ReplaceAll(s, "\n", " ")
		}
		return RichString(s)
	case *ast.String:
		return RichString(n.Value)
	case *ast.RawHTML:
		return RichString(r.rawHTMLText(n))
	case *ast.Emphasis:
		kind := "italic"
		if n.Level >= 2 {
			kind = "bold"
		}
		return RichSpan{Type: kind, Text: r.richInlines(n, inLink)}
	case *east.Strikethrough:
		return RichSpan{Type: "strikethrough", Text: r.richInlines(n, inLink)}
	case *spoilerNode:
		return RichSpan{Type: "spoiler", Text: r.richInlines(n, inLink)}
	case *ast.CodeSpan:
		return RichSpan{Type: "code", Text: RichString(r.codeSpanText(n))}
	case *ast.Link:
		return richLink(resolveRawText(n.Destination), r.richInlines(n, true))
	case *ast.AutoLink:
		label := string(n.URL(r.source))
		if n.AutoLinkType == ast.AutoLinkEmail {
			return RichSpan{Type: "email_address", Text: RichString(label), EmailAddress: strings.TrimPrefix(label, "mailto:")}
		}
		return richLink(label, RichString(label))
	case *ast.Image:
		alt := r.richInlines(n, true)
		if inLink {
			return alt
		}
		dest := resolveRawText(n.Destination)
		label := plainRichText(alt)
		if u, err := url.Parse(dest); err == nil && u.Scheme == "tg" && u.Host == "emoji" {
			id := u.Query().Get("id")
			if v, err := strconv.ParseUint(id, 10, 64); err != nil || v == 0 || strings.TrimSpace(label) == "" {
				return alt
			}
			return RichSpan{Type: "custom_emoji", CustomEmojiID: id, AlternativeText: label}
		}
		if symbol := r.cfg.imageSymbol; symbol != "" {
			if label == "" {
				alt = RichString(symbol)
			} else {
				alt = RichSequence{RichString(symbol + " "), alt}
			}
		}
		return richLink(dest, alt)
	case *east.TaskCheckBox:
		return nil // carried by the list item
	default:
		return r.richInlines(n, inLink)
	}
}

func richLink(dest string, label RichText) RichText {
	if dest == "" {
		return label
	}
	if strings.TrimSpace(plainRichText(label)) == "" {
		label = RichString(dest)
	}
	return RichSpan{Type: "url", URL: dest, Text: label}
}

func plainRichText(t RichText) string {
	var b strings.Builder
	var write func(RichText)
	write = func(t RichText) {
		switch v := t.(type) {
		case RichString:
			b.WriteString(string(v))
		case RichSequence:
			for _, child := range v {
				write(child)
			}
		case RichSpan:
			b.WriteString(v.AlternativeText)
			write(v.Text)
		}
	}
	write(t)
	return b.String()
}

func blockUnits(blocks []RichBlock) int {
	units := max(0, len(blocks)-1) * 2
	for _, b := range blocks {
		units += utf16Len(plainRichText(b.Text)) + blockUnits(b.Blocks)
		for _, item := range b.Items {
			units += blockUnits(item.Blocks)
		}
		for _, row := range b.Cells {
			for _, cell := range row {
				units += utf16Len(plainRichText(cell.Text))
			}
		}
	}
	return units
}
