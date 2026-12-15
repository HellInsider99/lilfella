// Package helpers holds the shared tools the bot and the downloaders use:
// yt-dlp, gallery-dl and ffmpeg wrappers, metadata reading, and Telegram
// caption and album formatting.
package helpers

import (
	"html"
	"strings"
	"unicode"
)

// MediaGroupLimit is the maximum number of items Telegram accepts in one album.
const MediaGroupLimit = 10

// CaptionLimit is the maximum caption length Telegram accepts, in UTF-16 code
// units, counted after HTML tags are removed.
const CaptionLimit = 1024

// MessageTextLimit is the maximum length of a text message, counted the same way.
const MessageTextLimit = 4096

// MediaCaption formats post text as an HTML expandable quote for a Telegram
// caption, trimming it to fit CaptionLimit. It returns "" for empty text.
func MediaCaption(description string) string {
	return expandableQuote(description, CaptionLimit)
}

// TextPostQuote formats the text of a post with no media as an HTML expandable
// quote for a text message, trimming it to fit MessageTextLimit. It returns ""
// for empty text.
func TextPostQuote(text string) string {
	return expandableQuote(text, MessageTextLimit)
}

func expandableQuote(text string, limit int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	return "<blockquote expandable>" + html.EscapeString(TruncateUTF16(text, limit)) + "</blockquote>"
}

// TruncateUTF16 shortens text to at most limit UTF-16 code units (how Telegram
// counts length), ending with "…" when it had to cut. It never splits a rune.
func TruncateUTF16(text string, limit int) string {
	length := 0
	for _, r := range text {
		length += utf16RuneLen(r)
	}
	if length <= limit {
		return text
	}

	const ellipsis = "…"
	budget := limit - utf16RuneLen([]rune(ellipsis)[0])
	used := 0
	for i, r := range text {
		if used+utf16RuneLen(r) > budget {
			return strings.TrimRightFunc(text[:i], unicode.IsSpace) + ellipsis
		}
		used += utf16RuneLen(r)
	}
	return text
}

func utf16RuneLen(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// CaptionOnce hands a caption to the first message sent for a post only, so
// posts split into several messages show the text once, under the first.
type CaptionOnce struct {
	html string
}

// NewCaptionOnce returns a CaptionOnce holding captionHTML.
func NewCaptionOnce(captionHTML string) *CaptionOnce {
	return &CaptionOnce{html: captionHTML}
}

// Take returns the caption the first time and "" after that.
func (c *CaptionOnce) Take() string {
	captionHTML := c.html
	c.html = ""
	return captionHTML
}

// ChunkSlice splits items into consecutive groups of at most size items,
// preserving order.
func ChunkSlice[T any](items []T, size int) [][]T {
	var groups [][]T
	for start := 0; start < len(items); start += size {
		end := min(start+size, len(items))
		groups = append(groups, items[start:end])
	}
	return groups
}
