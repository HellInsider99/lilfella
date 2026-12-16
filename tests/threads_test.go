package tests

import (
	"net/http"
	"strings"
	"testing"

	"lilfella/downloader/visual"
	"lilfella/helpers"
)

func TestThreadsPostCode(t *testing.T) {
	good := map[string]string{
		"https://www.threads.com/@zuck/post/DIE2cjxy0hO":                 "DIE2cjxy0hO",
		"https://threads.net/@some.user_1/post/Dg0aShEEuzX/?xmt=abc&x=1": "Dg0aShEEuzX",
		"http://www.threads.net/@nasa/post/DgqUeutEh_9":                  "DgqUeutEh_9",
	}
	for rawURL, want := range good {
		if got := visual.ThreadsPostCode(rawURL); got != want {
			t.Errorf("ThreadsPostCode(%q) = %q, want %q", rawURL, got, want)
		}
	}
	for _, rawURL := range []string{
		"https://www.threads.com/@zuck",
		"https://threads.com.evil.com/@zuck/post/DIE2cjxy0hO",
		"https://user@threads.com/@zuck/post/DIE2cjxy0hO",
		"https://threads.com:8443/@zuck/post/DIE2cjxy0hO",
		"ftp://threads.com/@zuck/post/DIE2cjxy0hO",
	} {
		if got := visual.ThreadsPostCode(rawURL); got != "" {
			t.Errorf("ThreadsPostCode(%q) = %q, want \"\"", rawURL, got)
		}
	}
}

func TestFindDownloadableMediaThreads(t *testing.T) {
	tests := []struct{ text, wantURL string }{
		{"look https://www.threads.com/@zuck/post/DIE2cjxy0hO", "https://www.threads.com/@zuck/post/DIE2cjxy0hO"},
		{"(https://www.threads.net/@nasa/post/DgqUeutEh_9?xmt=abc).", "https://www.threads.net/@nasa/post/DgqUeutEh_9?xmt=abc"},
		{"https://www.threads.com/share/_2KN0xqW1", "https://www.threads.com/share/_2KN0xqW1"},
		{"see threads.net: https://threads.net/share/_2KN0xqW1!", "https://threads.net/share/_2KN0xqW1"},
	}
	for _, test := range tests {
		gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
		if gotURL != test.wantURL || gotType != visual.LinkThreads || !ok {
			t.Errorf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, %q, true", test.text, gotURL, gotType, ok, test.wantURL, visual.LinkThreads)
		}
	}
	if _, _, ok := visual.FindDownloadableMedia("https://www.threads.com/@zuck"); ok {
		t.Error("a Threads profile link was taken for a post")
	}
}

func TestParseThreadsScraperResponse(t *testing.T) {
	body := `{"author":"mosseri","text":" Spotlight \n","items":[
		{"type":"photo","url":"https://scontent-iev1-1.cdninstagram.com/v/a.jpg?sig=1"},
		{"type":"video","url":"https://video.xx.fbcdn.net/o1/v/b.mp4?sig=2"}]}`
	post, err := visual.ParseThreadsScraperResponse(http.StatusOK, []byte(body))
	if err != nil {
		t.Fatalf("ParseThreadsScraperResponse returned %v", err)
	}
	if post.Author != "mosseri" || post.Text != "Spotlight" {
		t.Errorf("author, text = %q, %q; want %q, %q", post.Author, post.Text, "mosseri", "Spotlight")
	}
	if len(post.Items) != 2 || post.Items[0].Type != helpers.MediaImage || post.Items[1].Type != helpers.MediaVideo {
		t.Fatalf("items = %+v, want a photo then a video", post.Items)
	}

	textOnly, err := visual.ParseThreadsScraperResponse(http.StatusOK, []byte(`{"author":"zuck","text":"hi","items":[]}`))
	if err != nil || textOnly.Text != "hi" || len(textOnly.Items) != 0 {
		t.Errorf("text-only post = %+v, %v", textOnly, err)
	}
}

func TestParseThreadsScraperResponseErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"not found", http.StatusNotFound, `{"error":"not_found"}`, "not_found"},
		{"no error code", http.StatusBadGateway, `<html>`, "unknown"},
		{"bad json", http.StatusOK, `{`, "decode"},
		{"unknown type", http.StatusOK, `{"items":[{"type":"audio","url":"https://a.cdninstagram.com/x"}]}`, "unknown Threads media type"},
		{"foreign host", http.StatusOK, `{"items":[{"type":"photo","url":"https://evil.com/x.jpg"}]}`, "unexpected Threads media URL"},
		{"look-alike host", http.StatusOK, `{"items":[{"type":"photo","url":"https://cdninstagram.com.evil.com/x.jpg"}]}`, "unexpected Threads media URL"},
		{"plain http", http.StatusOK, `{"items":[{"type":"photo","url":"http://a.cdninstagram.com/x.jpg"}]}`, "unexpected Threads media URL"},
	}
	for _, test := range tests {
		_, err := visual.ParseThreadsScraperResponse(test.status, []byte(test.body))
		if err == nil || !strings.Contains(err.Error(), test.wantErr) {
			t.Errorf("%s: error = %v, want one containing %q", test.name, err, test.wantErr)
		}
	}
}

func TestIsThreadsShareURL(t *testing.T) {
	for _, rawURL := range []string{"https://www.threads.com/share/_2KN0xqW1", "https://threads.net/share/_2KN0xqW1/"} {
		if !visual.IsThreadsShareURL(rawURL) {
			t.Errorf("IsThreadsShareURL(%q) = false, want true", rawURL)
		}
	}
	for _, rawURL := range []string{
		"https://www.threads.com/@zuck/post/DIE2cjxy0hO",
		"https://www.threads.com/share/",
		"https://evil.com/share/_2KN0xqW1",
		"https://www.threads.com/share/a/b",
	} {
		if visual.IsThreadsShareURL(rawURL) {
			t.Errorf("IsThreadsShareURL(%q) = true, want false", rawURL)
		}
	}
}

func TestThreadsShareRedirectTarget(t *testing.T) {
	const share = "https://www.threads.com/share/_2KN0xqW1"
	good := map[string]string{
		"https://www.threads.com/@vavrykdima/post/DhAn7ZiiEzt?xmt=abc&slof=1": "https://www.threads.com/@vavrykdima/post/DhAn7ZiiEzt?xmt=abc&slof=1",
		"/@vavrykdima/post/DhAn7ZiiEzt":                                       "https://www.threads.com/@vavrykdima/post/DhAn7ZiiEzt",
		"https://www.threads.com/share/_2KN0xqW1":                             "https://www.threads.com/share/_2KN0xqW1",
	}
	for location, want := range good {
		got, err := visual.ThreadsShareRedirectTarget(share, location)
		if err != nil || got != want {
			t.Errorf("ThreadsShareRedirectTarget(%q) = %q, %v; want %q, nil", location, got, err, want)
		}
	}
	for _, location := range []string{
		"https://evil.com/@vavrykdima/post/DhAn7ZiiEzt",
		"https://www.threads.com/login",
		"//evil.com/share/_2KN0xqW1",
	} {
		if got, err := visual.ThreadsShareRedirectTarget(share, location); err == nil {
			t.Errorf("ThreadsShareRedirectTarget(%q) = %q, want an error", location, got)
		}
	}
}
