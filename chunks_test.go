package telegramify

import (
	"strings"
	"testing"
)

func TestRenderChunksKeepsFormatting(t *testing.T) {
	tests := []struct{ markdown, want string }{
		{"**" + strings.Repeat("x", 4100) + "**", strings.Repeat("x", 4100)},
		{"[source](https://example.org/" + strings.Repeat("x", 33000) + ")", "source"},
		{strings.Repeat("!", 3000), strings.Repeat("!", 3000)},
		{"> " + strings.Repeat("x", 4100), strings.Repeat("x", 4100)},
	}
	for _, tt := range tests {
		var visible strings.Builder
		for _, chunk := range RenderChunks(tt.markdown, DefaultMaxLength) {
			if utf16Len(chunk.Text) > DefaultMaxLength {
				t.Fatal("visible text exceeds limit")
			}
			reparsed := splitMarkup(chunk.MarkdownV2, DefaultMaxLength)
			if len(reparsed) != 1 || reparsed[0].Text != chunk.Text {
				t.Fatalf("rendered chunk is not self-contained: %q", chunk.Text[:min(32, len(chunk.Text))])
			}
			visible.WriteString(chunk.Text)
		}
		if visible.String() != tt.want {
			t.Fatalf("visible length=%d want %d", visible.Len(), len(tt.want))
		}
	}
}

func TestRenderNormalizesLinks(t *testing.T) {
	got := Markdownify("[![schema](https://example.org/img)](https://example.org/?a=1&amp;b=2)")
	if got != "[schema](https://example.org/?a=1&b=2)" {
		t.Fatalf("got %q", got)
	}
}

func TestChunkBoundaries(t *testing.T) {
	for _, suffix := range []string{"**foo**", "`foo`", "_foo_", "||foo||"} {
		chunks := RenderChunks("abc "+suffix, 4)
		if len(chunks) != 2 || chunks[0].MarkdownV2 != "abc " || chunks[1].Text != "foo" {
			t.Errorf("%q: %#v", suffix, chunks)
		}
	}
	if parts := Split(strings.Repeat("x", 5000), 6000); len(parts) != 2 || len(parts[0]) != 4096 {
		t.Fatal("plain limit")
	}
}

func TestChunkLinks(t *testing.T) {
	for _, tc := range []struct{ md, plain string }{
		{"[Планы\nна завтра](https://example.com)", "Планы на завтра"},
		{"[**Разбор `a[b]`**](https://example.com)", "Разбор a[b]"},
	} {
		parts := RenderChunks(tc.md, 4096)
		if len(parts) != 1 || parts[0].Text != tc.plain || !strings.HasSuffix(parts[0].MarkdownV2, "](https://example.com)") {
			t.Errorf("%#v", parts)
		}
	}
}
