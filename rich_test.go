package telegramify

import (
	"encoding/json"
	"reflect"
	"testing"
)

func checkJSON(t *testing.T, got any, want string) {
	t.Helper()
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s\nwant %s", data, want)
	}
}

func TestRichMessageBlocks(t *testing.T) {
	md := "## Цена **5!**\n\n> *hi*\n\n---\n\n```go\nx := `a`\n```"
	checkJSON(t, RenderRichMessage(md, WithHeadingSymbols("!", "!"), WithHorizontalRule("-"), WithExpandableThreshold(1)), `{
	"blocks":[
		{"type":"heading","size":2,"text":["Цена ",{"type":"bold","text":"5!"}]},
		{"type":"expandable_blockquote","blocks":[{"type":"paragraph","text":{"type":"italic","text":"hi"}}]},
		{"type":"divider"},
		{"type":"pre","language":"go","text":"x := \u0060a\u0060"}
	]}`)
	checkJSON(t, RenderRichMessage("> 😀", WithExpandableThreshold(2)), `{"blocks":[{"type":"blockquote","blocks":[{"type":"paragraph","text":"😀"}]}]}`)
	checkJSON(t, RenderRichMessage(" \n\n"), `{"blocks":[]}`)
}

func TestRichMessageList(t *testing.T) {
	checkJSON(t, RenderRichMessage("0. first\n   - [x] done\n   - [ ] later\n1. second"), `{"blocks":[
	{"type":"list","items":[
		{"type":"1","value":0,"blocks":[
			{"type":"paragraph","text":"first"},
			{"type":"list","items":[
				{"has_checkbox":true,"is_checked":true,"blocks":[{"type":"paragraph","text":"done"}]},
				{"has_checkbox":true,"blocks":[{"type":"paragraph","text":"later"}]}
			]}
		]},
		{"type":"1","value":1,"blocks":[{"type":"paragraph","text":"second"}]}
	]}
	]}`)
}

func TestRichMessageTable(t *testing.T) {
	checkJSON(t, RenderRichMessage("| a | b |\n| :-: | --: |\n| **c** | |"), `{"blocks":[
	{"type":"table","cells":[
		[{"text":"a","align":"center","valign":"middle","is_header":true},{"text":"b","align":"right","valign":"middle","is_header":true}],
		[{"text":{"type":"bold","text":"c"},"align":"center","valign":"middle"},{"text":"","align":"right","valign":"middle"}]
	]}
	]}`)
}

func TestRichMessageInlines(t *testing.T) {
	for _, tc := range []struct{ md, want string }{
		{"[**A &amp; B**](https://a.org)", `{"type":"url","url":"https://a.org","text":{"type":"bold","text":"A & B"}}`},
		{"<me@example.org>", `{"type":"email_address","email_address":"me@example.org","text":"me@example.org"}`},
		{"<https://a.org>", `{"type":"url","url":"https://a.org","text":"https://a.org"}`},
		{"![😀](tg://emoji?id=42)", `{"type":"custom_emoji","custom_emoji_id":"42","alternative_text":"😀"}`},
		{"![😀](tg://emoji?id=0)", `"😀"`},
		{"![alt](https://a.org/p)", `{"type":"url","url":"https://a.org/p","text":["🖼 ","alt"]}`},
		{"[![alt](image)](https://a.org)", `{"type":"url","url":"https://a.org","text":"alt"}`},
		{"||~~old~~||", `{"type":"spoiler","text":{"type":"strikethrough","text":"old"}}`},
		{"`a\nb`", `{"type":"code","text":"a b"}`},
		{`\*literal\* &amp; .!`, `"*literal* & .!"`},
	} {
		t.Run(tc.md, func(t *testing.T) { checkJSON(t, RenderRichMessage(tc.md).Blocks[0].Text, tc.want) })
	}
}
