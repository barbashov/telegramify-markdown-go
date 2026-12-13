package telegramify

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzRenderChunks(f *testing.F) {
	for _, md := range []string{"abc **foo**", "_😀_", "[**Разбор `a[b]`**](https://example.com)", "> **a**\n> b", "|a|b|\n|---|---|\n|1|2|", "```go\nfmt.Println(42)\n```"} {
		f.Add(md, uint16(4))
	}
	f.Fuzz(func(t *testing.T, md string, n uint16) {
		if len(md) > 8192 || !utf8.ValidString(md) {
			t.Skip()
		}
		limit := 1 + int(n)%4096
		for _, c := range RenderChunks(md, limit) {
			if !utf8.ValidString(c.Text) || !utf8.ValidString(c.MarkdownV2) || len(c.MarkdownV2) > telegramByteLimit || utf16Len(c.Text) > max(limit, 2) {
				t.Fatalf("invalid chunk: %#v", c)
			}
		}
	})
}

func FuzzStyledText(f *testing.F) {
	f.Add("привет 😀!", uint8(7))
	f.Fuzz(func(t *testing.T, s string, n uint8) {
		if !utf8.ValidString(s) || len(s) > 4096 || strings.ContainsAny(s, "\r\n\x00") {
			t.Skip()
		}
		s = strings.Map(func(r rune) rune {
			if r <= ' ' || strings.TrimSpace(string(r)) == "" {
				return 'x'
			}
			return r
		}, s)
		var out strings.Builder
		for _, c := range splitMarkup("*"+escapeText(s)+"*", 1+int(n)) {
			if !strings.HasPrefix(c.MarkdownV2, "*") || !strings.HasSuffix(c.MarkdownV2, "*") {
				t.Fatal("unbalanced emphasis")
			}
			out.WriteString(c.Text)
		}
		if out.String() != s {
			t.Fatal("lost visible text")
		}
	})
}

func FuzzRenderEntities(f *testing.F) {
	for _, s := range []string{"a **b *🚀* c**", "[**a`b`**](https://a.org)", "> ||~~test~~||", "![❤️](tg://emoji?id=42)", "- [x] ok\n  - nested"} {
		f.Add(s, uint16(3))
	}
	f.Fuzz(func(t *testing.T, md string, n uint16) {
		if len(md) > 8192 || !utf8.ValidString(md) {
			t.Skip()
		}
		limit := 1 + int(n)%4096
		for _, c := range RenderEntities(md, limit) {
			if !utf8.ValidString(c.Text) || strings.TrimSpace(c.Text) == "" || utf16Len(c.Text) > max(limit, 2) {
				t.Fatalf("invalid text %q", c.Text)
			}
			boundary := map[int]bool{0: true}
			end := 0
			for _, r := range c.Text {
				end += runeUTF16Len(r)
				boundary[end] = true
			}
			var stack []int
			last := 0
			for _, e := range c.Entities {
				stop := e.Offset + e.Length
				if e.Offset < last || e.Length <= 0 || !boundary[e.Offset] || !boundary[stop] {
					t.Fatalf("invalid range %#v in %q", e, c.Text)
				}
				last = e.Offset
				for len(stack) > 0 && e.Offset >= stack[len(stack)-1] {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 0 && stop > stack[len(stack)-1] {
					t.Fatalf("crossing ranges %#v", c)
				}
				stack = append(stack, stop)
			}
		}
	})
}
