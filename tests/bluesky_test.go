package tests

import (
	"testing"

	"lilfella/downloader/visual"
)

func TestParseBlueskyPostURL(t *testing.T) {
	tests := []struct {
		url, wantActor, wantRkey string
	}{
		{"https://bsky.app/profile/bsky.app/post/3n2m24be4e223", "bsky.app", "3n2m24be4e223"},
		{"https://bsky.app/profile/did:plc:z72i7hdynmk6r22z27h6tvur/post/3n2m24be4e223", "did:plc:z72i7hdynmk6r22z27h6tvur", "3n2m24be4e223"},
		{"https://www.bsky.app/profile/user.example.com/post/abc123/", "user.example.com", "abc123"},
	}
	for _, test := range tests {
		actor, rkey, err := visual.ParseBlueskyPostURL(test.url)
		if err != nil || actor != test.wantActor || rkey != test.wantRkey {
			t.Errorf("ParseBlueskyPostURL(%q) = %q, %q, %v; want %q, %q, nil", test.url, actor, rkey, err, test.wantActor, test.wantRkey)
		}
	}

	for _, bad := range []string{"https://bsky.app/profile/bsky.app", "https://example.com/profile/a/post/b"} {
		if _, _, err := visual.ParseBlueskyPostURL(bad); err == nil {
			t.Errorf("ParseBlueskyPostURL(%q) returned no error", bad)
		}
	}
}

func TestParseBlueskyPosts(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantText  string
		wantTypes []string
		wantURL   string
	}{
		{
			name: "images",
			body: `{"posts":[{"record":{"text":" two pics "},"embed":{"$type":"app.bsky.embed.images#view","images":[
				{"thumb":"https://cdn.bsky.app/t/1","fullsize":"https://cdn.bsky.app/img/feed_fullsize/plain/did:plc:x/bafk1"},
				{"thumb":"https://cdn.bsky.app/t/2","fullsize":"https://cdn.bsky.app/f/2"}]}}]}`,
			wantText:  "two pics",
			wantTypes: []string{"image", "image"},
			wantURL:   "https://cdn.bsky.app/img/feed_fullsize/plain/did:plc:x/bafk1@jpeg",
		},
		{
			name: "gallery",
			body: `{"posts":[{"record":{"text":"carousel"},"embed":{"$type":"app.bsky.embed.gallery#view","items":[
				{"$type":"app.bsky.embed.gallery#viewImage","fullsize":"https://cdn.bsky.app/f/1@jpeg"},
				{"$type":"app.bsky.embed.gallery#viewSomethingNew"}]}}]}`,
			wantText:  "carousel",
			wantTypes: []string{"image"},
			wantURL:   "https://cdn.bsky.app/f/1@jpeg",
		},
		{
			name: "video",
			body: `{"posts":[{"record":{"text":"clip"},"embed":{"$type":"app.bsky.embed.video#view",
				"playlist":"https://video.bsky.app/watch/did/cid/playlist.m3u8"}}]}`,
			wantText:  "clip",
			wantTypes: []string{"video"},
			wantURL:   "https://video.bsky.app/watch/did/cid/playlist.m3u8",
		},
		{
			name: "quote post with media",
			body: `{"posts":[{"record":{"text":"look"},"embed":{"$type":"app.bsky.embed.recordWithMedia#view",
				"record":{"record":{"uri":"at://did:plc:x/app.bsky.feed.post/y"}},
				"media":{"$type":"app.bsky.embed.images#view","images":[{"fullsize":"https://cdn.bsky.app/f/q"}]}}}]}`,
			wantText:  "look",
			wantTypes: []string{"image"},
			wantURL:   "https://cdn.bsky.app/f/q@jpeg",
		},
		{
			name: "external GIF",
			body: `{"posts":[{"record":{"text":"lol"},"embed":{"$type":"app.bsky.embed.external#view",
				"external":{"uri":"https://media.tenor.com/abc/AAAAC/cat.gif?hh=200&ww=300","title":"cat"}}}]}`,
			wantText:  "lol",
			wantTypes: []string{"gif"},
			wantURL:   "https://media.tenor.com/abc/AAAAC/cat.gif?hh=200&ww=300",
		},
		{
			name: "external link card",
			body: `{"posts":[{"record":{"text":"read this"},"embed":{"$type":"app.bsky.embed.external#view",
				"external":{"uri":"https://example.com/article","thumb":"https://cdn.bsky.app/t/x"}}}]}`,
			wantText: "read this",
		},
		{
			name:     "quote post without media",
			body:     `{"posts":[{"record":{"text":"agreed"},"embed":{"$type":"app.bsky.embed.record#view","record":{"uri":"at://x"}}}]}`,
			wantText: "agreed",
		},
		{
			name:     "text only",
			body:     `{"posts":[{"record":{"text":"just words"}}]}`,
			wantText: "just words",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			media, text, err := visual.ParseBlueskyPosts([]byte(test.body))
			if err != nil {
				t.Fatalf("ParseBlueskyPosts() error: %v", err)
			}
			if text != test.wantText {
				t.Errorf("text = %q, want %q", text, test.wantText)
			}
			if len(media) != len(test.wantTypes) {
				t.Fatalf("got %d media items, want %d: %+v", len(media), len(test.wantTypes), media)
			}
			for i, item := range media {
				if item.Type != test.wantTypes[i] {
					t.Errorf("item %d type = %q, want %q", i, item.Type, test.wantTypes[i])
				}
			}
			if test.wantURL != "" && media[0].URL != test.wantURL {
				t.Errorf("first URL = %q, want %q", media[0].URL, test.wantURL)
			}
		})
	}
}

func TestParseBlueskyPostsHidden(t *testing.T) {
	if _, _, err := visual.ParseBlueskyPosts([]byte(`{"posts":[]}`)); err == nil {
		t.Fatal("ParseBlueskyPosts() with no posts returned no error")
	}
}
