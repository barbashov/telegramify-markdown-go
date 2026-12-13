package telegramify

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEntitiesOffsets(t *testing.T) {
	checkJSON(t, RenderEntities("😀 **аб *🚀* в**!", 0), `[
		{"text":"😀 аб 🚀 в!","entities":[
			{"type":"bold","offset":3,"length":7},
			{"type":"italic","offset":6,"length":2}
		]}
	]`)
	checkJSON(t, RenderEntities("a **[😀bc](https://a.org)**", 3), `[
		{"text":"a "},
		{"text":"😀b","entities":[
			{"type":"bold","offset":0,"length":3},
			{"type":"text_link","url":"https://a.org","offset":0,"length":3}
		]},
		{"text":"c","entities":[
			{"type":"bold","offset":0,"length":1},
			{"type":"text_link","url":"https://a.org","offset":0,"length":1}
		]}
	]`)
}

func TestEntitiesCode(t *testing.T) {
	checkJSON(t, RenderEntities("**a`b`c** [`d`](https://a.org)", 0), `[
		{"text":"abc d","entities":[
			{"type":"bold","offset":0,"length":1},
			{"type":"code","offset":1,"length":1},
			{"type":"bold","offset":2,"length":1},
			{"type":"text_link","url":"https://a.org","offset":4,"length":1}
		]}
	]`)
	checkJSON(t, RenderEntities("```go\na\\b`\n```", 2), `[
		{"text":"a\\","entities":[{"type":"pre","language":"go","offset":0,"length":2}]},
		{"text":"b\u0060","entities":[{"type":"pre","language":"go","offset":0,"length":2}]}
	]`)
}

func TestEntitiesEmoji(t *testing.T) {
	checkJSON(t, RenderEntities("a![😀](tg://emoji?id=42)![😀](tg://emoji?id=42)", 4), `[
		{"text":"a😀","entities":[{"type":"custom_emoji","custom_emoji_id":"42","offset":1,"length":2}]},
		{"text":"😀","entities":[{"type":"custom_emoji","custom_emoji_id":"42","offset":0,"length":2}]}
	]`)
	checkJSON(t, RenderEntities("![😀](tg://emoji?id=42)![😀](tg://emoji?id=42)", 0), `[
		{"text":"😀😀","entities":[
			{"type":"custom_emoji","custom_emoji_id":"42","offset":0,"length":2},
			{"type":"custom_emoji","custom_emoji_id":"42","offset":2,"length":2}
		]}
	]`)
	checkJSON(t, RenderEntities("![❤️](tg://emoji?id=42)", 1), `[{"text":"❤"},{"text":"️"}]`)
}

func TestEntitiesBlocks(t *testing.T) {
	checkJSON(t, RenderEntities("# **Title**\n\n> ||~~no~~||", 0, WithHeadingSymbols("➤"), WithExpandableThreshold(1)), `[
		{"text":"➤ Title\n\nno","entities":[
			{"type":"bold","offset":2,"length":5},
			{"type":"underline","offset":2,"length":5},
			{"type":"expandable_blockquote","offset":9,"length":2},
			{"type":"spoiler","offset":9,"length":2},
			{"type":"strikethrough","offset":9,"length":2}
		]}
	]`)
	checkJSON(t, RenderEntities("> > **ok**", 0, WithCiteExpandable(false)), `[
		{"text":"ok","entities":[{"type":"blockquote","offset":0,"length":2},{"type":"bold","offset":0,"length":2}]}
	]`)
	checkJSON(t, RenderEntities("> go [here](https://a.org)", 0), `[
		{"text":"go here","entities":[{"type":"text_link","offset":3,"length":4,"url":"https://a.org"}]}
	]`)
	checkJSON(t, RenderEntities("3. one\n   - [x] ok\n   - two\n\n---", 0, WithUnorderedMarker("+"), WithTaskSymbols("✔", "-"), WithHorizontalRule("=")), `[
		{"text":"3. one\n  ✔ ok\n  + two\n\n="}
	]`)
	checkJSON(t, RenderEntities("| **a** |\n| --- |\n| `b` |", 0), `[
		{"text":"| a |\n|---|\n| b |","entities":[{"type":"pre","offset":0,"length":17}]}
	]`)
}

func TestEntitiesLimits(t *testing.T) {
	if len(RenderEntities(" \n", 0)) != 0 {
		t.Fatal("empty input")
	}
	for _, limit := range []int{-1, 0, 1, 3, 4097} {
		s := strings.Repeat("😀я", 1500)
		var out strings.Builder
		for _, c := range RenderEntities("**"+s+"**", limit) {
			n := utf16Len(c.Text)
			if !utf8.ValidString(c.Text) || n > max(2, messageLimit(limit)) || len(c.Entities) != 1 || c.Entities[0] != (MessageEntity{Type: "bold", Length: n}) {
				t.Fatalf("limit %d: invalid chunk %#v", limit, c)
			}
			out.WriteString(c.Text)
		}
		if out.String() != s {
			t.Fatalf("limit %d lost visible text", limit)
		}
	}
}

func TestEntitiesQuoteBoundaries(t *testing.T) {
	checkJSON(t, RenderEntities("> first\n>\n> second\n>\n> `x`\n>\n> end", 0), `[
		{"text":"first\n\nsecond\n\nx\n\nend","entities":[
			{"type":"blockquote","offset":0,"length":13},
			{"type":"code","offset":15,"length":1},
			{"type":"blockquote","offset":18,"length":3}
		]}
	]`)
	checkJSON(t, RenderEntities("> - [link](https://a.org)", 0), `[
		{"text":"• link","entities":[{"type":"text_link","url":"https://a.org","offset":2,"length":4}]}
	]`)
}

func TestEntitiesLiteralText(t *testing.T) {
	checkJSON(t, RenderEntities("##### <me@example.org>\n\n![cat](https://a.org) &amp; \\*!", 0, WithImageSymbol("")), `[
		{"text":"me@example.org\n\ncat & *!","entities":[
			{"type":"italic","offset":0,"length":14},
			{"type":"text_link","url":"mailto:me@example.org","offset":0,"length":14},
			{"type":"text_link","url":"https://a.org","offset":16,"length":3}
		]}
	]`)
}
