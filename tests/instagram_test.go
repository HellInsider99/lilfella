package tests

import (
	"testing"

	"lilfella/downloader/visual"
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

func TestInstagramMediaRejectsURLWithoutShortcode(t *testing.T) {
	if _, _, err := visual.InstagramMedia("https://www.instagram.com/accounts/login/"); err == nil {
		t.Fatal("InstagramMedia() error = nil, want missing-shortcode error")
	}
}

func TestIsInstagramShareURL(t *testing.T) {
	for _, rawURL := range []string{
		"https://www.instagram.com/share/ENBtTW3-v",
		"https://instagram.com/share/ENBtTW3-v/?igsh=abc",
		"https://www.instagram.com/share/reel/ENBtTW3-v",
		"https://www.instagram.com/share/p/ENBtTW3-v/",
	} {
		if !visual.IsInstagramShareURL(rawURL) {
			t.Errorf("IsInstagramShareURL(%q) = false, want true", rawURL)
		}
	}
	for _, rawURL := range []string{
		"https://www.instagram.com/reel/ABC123/",
		"https://www.instagram.com/share/",
		"https://www.instagram.com/share/a/b/c",
		"https://instagram.com.evil.com/share/ENBtTW3-v",
		"https://user@www.instagram.com/share/ENBtTW3-v",
	} {
		if visual.IsInstagramShareURL(rawURL) {
			t.Errorf("IsInstagramShareURL(%q) = true, want false", rawURL)
		}
	}
}

func TestInstagramShareRedirectTarget(t *testing.T) {
	const share = "https://instagram.com/share/ENBtTW3-v"
	good := map[string]string{
		"https://www.instagram.com/reel/DhTqDaug1cR/?gwpx=abc": "https://www.instagram.com/reel/DhTqDaug1cR/?gwpx=abc",
		"/p/DhTqDaug1cR/": "https://instagram.com/p/DhTqDaug1cR/",
		"https://www.instagram.com/share/ENBtTW3-v": "https://www.instagram.com/share/ENBtTW3-v",
	}
	for location, want := range good {
		got, err := visual.InstagramShareRedirectTarget(share, location)
		if err != nil || got != want {
			t.Errorf("InstagramShareRedirectTarget(%q) = %q, %v; want %q, nil", location, got, err, want)
		}
	}
	for _, location := range []string{
		"https://evil.com/reel/DhTqDaug1cR/",
		"https://www.instagram.com/accounts/login/",
		"//evil.com/share/ENBtTW3-v",
	} {
		if got, err := visual.InstagramShareRedirectTarget(share, location); err == nil {
			t.Errorf("InstagramShareRedirectTarget(%q) = %q, want an error", location, got)
		}
	}
}
