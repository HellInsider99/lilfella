package tests

import (
	"testing"

	"deezer-bot/downloader/visual"
)

func TestInstagramShortcode(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "reel", url: "https://www.instagram.com/reel/ABC_123-def/", want: "ABC_123-def"},
		{name: "reels path", url: "https://www.instagram.com/reels/DesoBEUsO2_/", want: "DesoBEUsO2_"},
		{name: "mobile reel", url: "https://m.instagram.com/reel/ABC_123-def/", want: "ABC_123-def"},
		{name: "post", url: "https://instagram.com/p/ABC123/?img_index=1", want: "ABC123"},
		{name: "untrusted host", url: "https://instagram.com.example.org/reel/ABC123/", want: ""},
		{name: "unsupported scheme", url: "ftp://instagram.com/reel/ABC123/", want: ""},
		{name: "not an Instagram post", url: "https://instagram.com/accounts/login/", want: ""},
		{name: "empty", url: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := visual.InstagramShortcode(test.url); got != test.want {
				t.Fatalf("InstagramShortcode(%q) = %q, want %q", test.url, got, test.want)
			}
		})
	}
}

func TestInstagramReelRejectsURLWithoutShortcode(t *testing.T) {
	path, cleanup, err := visual.InstagramReel("https://www.instagram.com/accounts/login/")
	if err == nil {
		cleanup()
		t.Fatal("InstagramReel() error = nil, want missing-shortcode error")
	}
	if path != "" {
		t.Errorf("InstagramReel() path = %q, want empty", path)
	}
}

func TestInstagramMediaRejectsURLWithoutShortcode(t *testing.T) {
	if _, _, err := visual.InstagramMedia("https://www.instagram.com/accounts/login/"); err == nil {
		t.Fatal("InstagramMedia() error = nil, want missing-shortcode error")
	}
}
