package tests

import (
	"testing"

	"lilfella/downloader/visual"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestFindDownloadableMedia(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		wantURL   string
		wantType  string
		wantFound bool
	}{
		{
			name:      "reel URL",
			text:      "Check this out https://www.instagram.com/reel/ABC123/?igsh=abc",
			wantURL:   "https://www.instagram.com/reel/ABC123/?igsh=abc",
			wantType:  "instagram",
			wantFound: true,
		},
		{
			name:      "reels URL",
			text:      "https://www.instagram.com/reels/DesoBEUsO2_/",
			wantURL:   "https://www.instagram.com/reels/DesoBEUsO2_/",
			wantType:  "instagram",
			wantFound: true,
		},
		{
			name:      "Instagram share URL",
			text:      "look https://www.instagram.com/share/ENBtTW3-v!",
			wantURL:   "https://www.instagram.com/share/ENBtTW3-v",
			wantType:  "instagram",
			wantFound: true,
		},
		{
			name:      "mobile Instagram reel URL",
			text:      "https://m.instagram.com/reel/ABC123/",
			wantURL:   "https://m.instagram.com/reel/ABC123/",
			wantType:  "instagram",
			wantFound: true,
		},
		{
			name:      "TikTok video URL",
			text:      "https://www.tiktok.com/@user/video/1234567890",
			wantURL:   "https://www.tiktok.com/@user/video/1234567890",
			wantType:  "tiktok",
			wantFound: true,
		},
		{
			name:      "TikTok short URL",
			text:      "https://vm.tiktok.com/ZM123456/",
			wantURL:   "https://vm.tiktok.com/ZM123456/",
			wantType:  "tiktok",
			wantFound: true,
		},
		{
			name:      "TikTok share path",
			text:      "https://www.tiktok.com/t/ZM123456/",
			wantURL:   "https://www.tiktok.com/t/ZM123456/",
			wantType:  "tiktok",
			wantFound: true,
		},
		{
			name:      "TikTok photo post URL",
			text:      "https://www.tiktok.com/@user/photo/1234567890",
			wantURL:   "https://www.tiktok.com/@user/photo/1234567890",
			wantType:  "tiktok",
			wantFound: true,
		},
		{
			name:      "post URL with trailing punctuation",
			text:      "https://www.instagram.com/p/ABC123/.",
			wantURL:   "https://www.instagram.com/p/ABC123/",
			wantType:  "instagram",
			wantFound: true,
		},
		{
			name: "unsupported Instagram URL",
			text: "https://www.instagram.com/stories/user/123/",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
			if gotURL != test.wantURL || gotType != test.wantType || ok != test.wantFound {
				t.Fatalf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, %q, %t",
					test.text, gotURL, gotType, ok, test.wantURL, test.wantType, test.wantFound)
			}
		})
	}
}

func TestFindDownloadableMediaInMessageTextLink(t *testing.T) {
	message := &tgbotapi.Message{
		Text: "ось рілс",
		Entities: []tgbotapi.MessageEntity{
			{Type: "text_link", URL: "https://www.instagram.com/reel/ABC123/"},
		},
	}

	gotURL, gotType, ok := visual.FindDownloadableMediaInMessage(message)
	if gotURL != "https://www.instagram.com/reel/ABC123/" || gotType != "instagram" || !ok {
		t.Fatalf("FindDownloadableMediaInMessage() = %q, %q, %t; want Instagram reel URL", gotURL, gotType, ok)
	}
}

func TestFindDownloadableMediaReddit(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantURL string
	}{
		{name: "post", text: "https://www.reddit.com/r/golang/comments/abc123/example/", wantURL: "https://www.reddit.com/r/golang/comments/abc123/example/"},
		{name: "old post", text: "https://old.reddit.com/r/golang/comments/abc123/example/", wantURL: "https://old.reddit.com/r/golang/comments/abc123/example/"},
		{name: "gallery", text: "https://reddit.com/r/golang/gallery/abc123", wantURL: "https://reddit.com/r/golang/gallery/abc123"},
		{name: "short link", text: "https://redd.it/abc123", wantURL: "https://redd.it/abc123"},
		{name: "punctuation", text: "дивись тут: https://redd.it/abc123.", wantURL: "https://redd.it/abc123"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
			if gotURL != test.wantURL || gotType != "reddit" || !ok {
				t.Fatalf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, reddit, true",
					test.text, gotURL, gotType, ok, test.wantURL)
			}
		})
	}
}

func TestFindDownloadableMediaTwitter(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantURL string
	}{
		{
			name:    "X URL",
			text:    "https://x.com/user/status/123456",
			wantURL: "https://x.com/user/status/123456",
		},
		{
			name:    "Twitter URL",
			text:    "https://twitter.com/user/status/123456",
			wantURL: "https://twitter.com/user/status/123456",
		},
		{
			name:    "vxtwitter URL",
			text:    "https://vxtwitter.com/user/status/123456",
			wantURL: "https://vxtwitter.com/user/status/123456",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
			if gotURL != test.wantURL || gotType != "twitter" || !ok {
				t.Fatalf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, twitter, true",
					test.text, gotURL, gotType, ok, test.wantURL)
			}
		})
	}
}

func TestFindDownloadableMediaBluesky(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantURL string
	}{
		{
			name:    "handle URL",
			text:    "look https://bsky.app/profile/bsky.app/post/3n2m24be4e223",
			wantURL: "https://bsky.app/profile/bsky.app/post/3n2m24be4e223",
		},
		{
			name:    "DID URL with trailing punctuation",
			text:    "(https://bsky.app/profile/did:plc:z72i7hdynmk6r22z27h6tvur/post/3n2m24be4e223).",
			wantURL: "https://bsky.app/profile/did:plc:z72i7hdynmk6r22z27h6tvur/post/3n2m24be4e223",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
			if gotURL != test.wantURL || gotType != visual.LinkBluesky || !ok {
				t.Fatalf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, bluesky, true",
					test.text, gotURL, gotType, ok, test.wantURL)
			}
		})
	}

	if _, _, ok := visual.FindDownloadableMedia("https://bsky.app/profile/bsky.app"); ok {
		t.Error("a Bluesky profile link was taken for a post")
	}
}
