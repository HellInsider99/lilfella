package tests

import (
	"fmt"
	"strings"
	"testing"

	"lilfella/helpers"
)

func TestChunkSlice(t *testing.T) {
	media := make([]helpers.MediaFile, 23)
	for i := range media {
		media[i] = helpers.MediaFile{Path: fmt.Sprintf("%03d.jpg", i+1), Type: "image"}
	}

	groups := helpers.ChunkSlice(media, helpers.MediaGroupLimit)
	wantSizes := []int{10, 10, 3}
	if len(groups) != len(wantSizes) {
		t.Fatalf("got %d groups, want %d", len(groups), len(wantSizes))
	}
	next := 0
	for i, group := range groups {
		if len(group) != wantSizes[i] {
			t.Errorf("group %d has %d items, want %d", i, len(group), wantSizes[i])
		}
		for _, item := range group {
			if item != media[next] {
				t.Fatalf("item order broken at %d: got %q, want %q", next, item.Path, media[next].Path)
			}
			next++
		}
	}

	if got := helpers.ChunkSlice[helpers.MediaFile](nil, helpers.MediaGroupLimit); len(got) != 0 {
		t.Errorf("ChunkSlice(nil) = %v, want no groups", got)
	}
}

func TestMediaCaption(t *testing.T) {
	if got := helpers.MediaCaption("  \n "); got != "" {
		t.Errorf("MediaCaption(blank) = %q, want empty", got)
	}

	got := helpers.MediaCaption("Tom & <Jerry> 🐭")
	want := "<blockquote expandable>Tom &amp; &lt;Jerry&gt; 🐭</blockquote>"
	if got != want {
		t.Errorf("MediaCaption() = %q, want %q", got, want)
	}
}

func TestTruncateUTF16(t *testing.T) {
	if got := helpers.TruncateUTF16("short", 10); got != "short" {
		t.Errorf("TruncateUTF16(short) = %q, want unchanged", got)
	}

	// Each emoji is 2 UTF-16 units: 6 emojis = 12 units > 9.
	got := helpers.TruncateUTF16("🐭🐭🐭🐭🐭🐭", 9)
	if got != "🐭🐭🐭🐭…" {
		t.Errorf("TruncateUTF16(emojis) = %q, want %q", got, "🐭🐭🐭🐭…")
	}

	long := strings.Repeat("a", 2000)
	got = helpers.TruncateUTF16(long, helpers.CaptionLimit)
	if n := len([]rune(got)); n != helpers.CaptionLimit {
		t.Errorf("TruncateUTF16(long) has %d runes, want %d", n, helpers.CaptionLimit)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("TruncateUTF16(long) = %q..., want trailing ellipsis", got[:10])
	}
}

func TestCaptionOnce(t *testing.T) {
	caption := helpers.NewCaptionOnce("<blockquote>hi</blockquote>")
	if got := caption.Take(); got != "<blockquote>hi</blockquote>" {
		t.Errorf("first Take() = %q, want the caption", got)
	}
	if got := caption.Take(); got != "" {
		t.Errorf("second Take() = %q, want empty", got)
	}
}

func TestTextPostQuoteAllowsMessageLength(t *testing.T) {
	text := strings.Repeat("a", 2000)
	if got := helpers.TextPostQuote(text); got != "<blockquote expandable>"+text+"</blockquote>" {
		t.Errorf("TextPostQuote() cut a 2000-character text")
	}
	if got := helpers.MediaCaption(text); !strings.HasSuffix(got, "…</blockquote>") {
		t.Errorf("MediaCaption() did not cut a 2000-character text to the caption limit")
	}
	if got := helpers.TextPostQuote("  "); got != "" {
		t.Errorf("TextPostQuote(blank) = %q, want empty", got)
	}
}

func TestTitledMediaCaption(t *testing.T) {
	tests := []struct {
		name, title, body, want string
	}{
		{"title and body", "Cats & dogs", "Body <text>", "<b>Cats &amp; dogs</b>\n<blockquote expandable>Body &lt;text&gt;</blockquote>"},
		{"title only", "Just a title", "", "<b>Just a title</b>"},
		{"body only", "", "Only body", "<blockquote expandable>Only body</blockquote>"},
		{"neither", " ", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := helpers.TitledMediaCaption(test.title, test.body); got != test.want {
				t.Errorf("TitledMediaCaption(%q, %q) = %q, want %q", test.title, test.body, got, test.want)
			}
		})
	}
}

func TestTitledMediaCaptionFitsCaptionLimit(t *testing.T) {
	title := strings.Repeat("t", 300)
	got := helpers.TitledMediaCaption(title, strings.Repeat("b", 2000))
	visible := strings.NewReplacer("<b>", "", "</b>", "", "<blockquote expandable>", "", "</blockquote>", "").Replace(got)
	if n := len([]rune(visible)); n > helpers.CaptionLimit {
		t.Errorf("caption has %d visible characters, limit %d", n, helpers.CaptionLimit)
	}
	if !strings.HasPrefix(got, "<b>"+title+"</b>\n") || !strings.HasSuffix(got, "…</blockquote>") {
		t.Errorf("TitledMediaCaption() should keep the title whole and cut the body: %q", got[:60])
	}
}
