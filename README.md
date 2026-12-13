# telegramify-markdown-go

[![Go Reference](https://pkg.go.dev/badge/github.com/barbashov/telegramify-markdown-go.svg)](https://pkg.go.dev/github.com/barbashov/telegramify-markdown-go)
[![test](https://github.com/barbashov/telegramify-markdown-go/actions/workflows/test.yml/badge.svg)](https://github.com/barbashov/telegramify-markdown-go/actions/workflows/test.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/barbashov/telegramify-markdown-go)](https://goreportcard.com/report/github.com/barbashov/telegramify-markdown-go)

Convert standard Markdown for the [Telegram Bot API](https://core.telegram.org/bots/api).
**MarkdownV2 is the default**. Use `RenderEntities` or `RenderRichMessage` to
request structured output for a specific call.

Telegram's MarkdownV2 supports only a small subset of Markdown and requires many
ASCII punctuation characters (``_ * [ ] ( ) ~ ` > # + - = | { } . !``) to be
backslash-escaped — getting any of it wrong makes the Bot API reject your
message with `400 Bad Request`. This library takes arbitrary Markdown, escapes
it correctly, and maps unsupported constructs (headings, tables, images, task
lists, …) onto the closest Telegram-compatible representation, so you can just
send the result with `parse_mode = "MarkdownV2"`.

This is a Go port of the Python library
[telegramify-markdown](https://github.com/sudoskys/telegramify-markdown),
covering its core Markdown → MarkdownV2 string conversion plus message
splitting. Parsing is done with [goldmark](https://github.com/yuin/goldmark).

## Install

```sh
go get github.com/barbashov/telegramify-markdown-go
```

Requires Go 1.22+.

## Quick start

```go
package main

import (
	"fmt"

	telegramify "github.com/barbashov/telegramify-markdown-go"
)

func main() {
	md := "## Shopping list\n\nDon't forget **milk** and `eggs`! Cost: $3.50."
	out := telegramify.Markdownify(md)
	fmt.Println(out)
	// ✏️ *__Shopping list__*
	//
	// Don't forget *milk* and `eggs`\! Cost: $3\.50\.
}
```

Then send it with your Telegram bot library of choice using
`parse_mode = "MarkdownV2"`. For example, with
[go-telegram-bot-api](https://github.com/go-telegram-bot-api/telegram-bot-api):

```go
msg := tgbotapi.NewMessage(chatID, telegramify.Markdownify(text))
msg.ParseMode = tgbotapi.ModeMarkdownV2
bot.Send(msg)
```

## Splitting long messages

Telegram limits the visible text of a message to 4096 characters.
`Split` counts visible UTF-16 units conservatively and keeps formatting
balanced across chunks. `RenderChunks` also provides the plain text of each
chunk so callers can retry a failed formatting request without markup.

```go
for _, chunk := range telegramify.RenderChunks(longText, telegramify.DefaultMaxLength) {
	msg := tgbotapi.NewMessage(chatID, chunk.MarkdownV2)
	msg.ParseMode = tgbotapi.ModeMarkdownV2
	bot.Send(msg)
}
```

Both splitters cap the requested limit at 4096. Link labels are normalized to one line.
A limit of 1 cannot fit an astral rune. In that case the rune stays intact.

## Optional renderers

All renderers use the same CommonMark/GFM parser. Each call has its own options.
The structured renderers return Go values with Bot API JSON tags and require
no Telegram SDK. These examples write the request bodies to standard output.

### Message entities

For [sendMessage](https://core.telegram.org/bots/api#sendmessage), include
`text` and [`entities`](https://core.telegram.org/bots/api#messageentity)
and omit `parse_mode`. Each chunk has its own UTF-16 offsets and lengths.

```go
for _, chunk := range telegramify.RenderEntities("😀 **Hi**!", 4096) {
    request := struct {
        ChatID int64 `json:"chat_id"`
        telegramify.EntityChunk
    }{chatID, chunk}
    if err := json.NewEncoder(os.Stdout).Encode(request); err != nil {
        log.Fatal(err)
    }
}
```

The visible text is `😀 Hi!`. The bold range starts at offset 3 and has length 2.
Limits and heading, list, table and divider presentation follow the MarkdownV2
renderer. Formatting continues across chunk boundaries. For incompatible nested
styles, code takes precedence over emphasis, a link over code in its label, and
links, code and custom emoji over paragraph quotation.

### Rich messages

For [sendRichMessage](https://core.telegram.org/bots/api#sendrichmessage),
pass the result as the [`rich_message`](https://core.telegram.org/bots/api#inputrichmessage)
field. The renderer returns one document. It does not split blocks across messages.

```go
msg := telegramify.RenderRichMessage("## Plan\n\n- [x] Write **tests**")
if len(msg.Blocks) > 0 {
    request := map[string]any{"chat_id": chatID, "rich_message": msg}
    if err := json.NewEncoder(os.Stdout).Encode(request); err != nil {
        log.Fatal(err)
    }
}
```

Headings, numbered and bulleted lists, checkboxes, dividers and tables use
native blocks, so their text marker options have no effect. Quote settings and
`WithImageSymbol` still apply. Ordinary images become links. The library never
downloads media.

## Supported Markdown (MarkdownV2)

| Markdown | Rendered as |
| --- | --- |
| `**bold**` | `*bold*` |
| `_italic_` / `*italic*` | `_italic_` |
| `~~strike~~` | `~strike~` |
| `` `code` `` | `` `code` `` (only `` ` `` and `\` escaped inside) |
| ```` ```lang … ``` ```` | fenced code block, language preserved |
| `[text](url)` | `[text](url)` (only `)` and `\` escaped in the URL) |
| `![alt](url)` | link with an image prefix, e.g. `[🖼 alt](url)` |
| `![👍](tg://emoji?id=…)` | Telegram custom emoji (kept as `![…](…)`) |
| `# H1` … `###### H6` | emoji prefix + bold/underline/italic styling per level |
| `- item` / `1. item` | `• item` / `1\. item` (with nesting) |
| `- [x] done` | task list with ✅ / ☐ markers |
| `> quote` | blockquote; long quotes become **expandable** |
| tables | monospace block, compact for wide or heavily padded tables |
| `---` | a horizontal-rule string (`————————`) |
| `\|\|spoiler\|\|` | `\|\|spoiler\|\|` (Telegram spoiler) |

Bare URLs in text are **not** auto-linkified — they are left as plain (escaped)
text, matching how most chat content is authored.

## Configuration

`Markdownify` accepts functional options:

```go
out := telegramify.Markdownify(md,
	telegramify.WithHeadingSymbols("➤"),          // prefixes for H1..H6
	telegramify.WithImageSymbol("🏞"),             // prefix for image links
	telegramify.WithHorizontalRule("──────"),     // thematic break string
	telegramify.WithTaskSymbols("✔", "▢"),        // done / todo markers
	telegramify.WithUnorderedMarker("·"),         // bullet for unordered lists
	telegramify.WithCiteExpandable(false),        // disable expandable blockquotes
	telegramify.WithExpandableThreshold(120),     // length (UTF-16) to expand at
)
```

## Scope

This library handles conversion and splitting. The caller handles Bot API requests.
The Python library's async pipeline, code-file extraction and Mermaid image
rendering are outside the scope of this port.

## License

[MIT](LICENSE). Port of [telegramify-markdown](https://github.com/sudoskys/telegramify-markdown)
(© 2024 Jasmine), which is also MIT-licensed.
