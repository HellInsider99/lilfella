package tests

import (
	"testing"

	"lilfella/downloader/visual"
)

func TestValidateRedditURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "post", url: "https://www.reddit.com/r/golang/comments/abc123/example/"},
		{name: "gallery", url: "https://www.reddit.com/r/golang/gallery/abc123"},
		{name: "short", url: "https://redd.it/abc123"},
		{name: "old host", url: "https://old.reddit.com/r/golang/comments/abc123/example/"},
		{name: "untrusted host", url: "https://reddit.com.example.org/r/golang/comments/abc123/", wantErr: true},
		{name: "unsupported scheme", url: "ftp://reddit.com/r/golang/comments/abc123/", wantErr: true},
		{name: "empty short", url: "https://redd.it/", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := visual.ValidateRedditURL(test.url)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateRedditURL(%q) error = %v, wantErr %t", test.url, err, test.wantErr)
			}
		})
	}
}

func TestParseRedditMediaGallery(t *testing.T) {
	output := []byte(`{"entries":[
		{"url":"https://preview.redd.it/one.jpg?width=1080&format=pjpg","ext":"jpg"},
		{"url":"https://preview.redd.it/two.jpg?width=1080&format=pjpg","ext":"jpg"}
	]}`)
	items, _, err := visual.ParseRedditYTDlpMedia(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("parseRedditMedia() returned %d items, want 2", len(items))
	}
	if items[0].Type != "image" || items[0].URL != "https://preview.redd.it/one.jpg?width=1080&format=pjpg" {
		t.Errorf("first item = %#v", items[0])
	}
}

func TestParseRedditMediaVideo(t *testing.T) {
	items, _, err := visual.ParseRedditYTDlpMedia([]byte(`{"url":"https://v.redd.it/video/DASH_720.mp4","ext":"mp4","vcodec":"h264"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Type != "video" {
		t.Fatalf("parseRedditMedia() = %#v, want video item", items)
	}
}

func TestParseRedditMediaVideoFormats(t *testing.T) {
	output := []byte(`{"formats":[
		{"url":"https://v.redd.it/video/audio","ext":"m4a","vcodec":"none","acodec":"aac"},
		{"url":"https://v.redd.it/video/DASH_720.mp4","ext":"mp4","vcodec":"h264"}
	]}`)
	items, _, err := visual.ParseRedditYTDlpMedia(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Type != "video" {
		t.Fatalf("ParseRedditYTDlpMedia() = %#v, want one video item", items)
	}
}

func TestRedditImageFromUnsupportedMediaURL(t *testing.T) {
	output := []byte("ERROR: Unsupported URL : https://www.reddit.com/media?url=https%3A%2F%2Fpreview.redd.it%2Fimage.jpeg%3Fwidth%3D1080\n")
	item, ok := visual.RedditImageFromUnsupportedURL(output)
	if !ok {
		t.Fatal("RedditImageFromUnsupportedURL() found no image")
	}
	if item.Type != "image" || item.URL != "https://preview.redd.it/image.jpeg?width=1080" {
		t.Errorf("RedditImageFromUnsupportedURL() = %#v", item)
	}
}

func TestRedditImageFromUnsupportedURLRejectsUntrustedHosts(t *testing.T) {
	output := []byte("ERROR: Unsupported URL: https://www.reddit.com/media?url=https%3A%2F%2Fevil.example%2Fimage.jpeg\n")
	if _, ok := visual.RedditImageFromUnsupportedURL(output); ok {
		t.Fatal("RedditImageFromUnsupportedURL() accepted untrusted media host")
	}
}

func TestParseRedditMediaText(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{name: "title only", output: `{"title":"Cool pic","url":"https://i.redd.it/a.jpg","ext":"jpg"}`, want: "Cool pic"},
		{name: "title and body", output: `{"title":"Cool pic","description":"Taken today","url":"https://i.redd.it/a.jpg","ext":"jpg"}`, want: "Cool pic\n\nTaken today"},
		{name: "body repeats title", output: `{"title":"Same","description":"Same","url":"https://i.redd.it/a.jpg","ext":"jpg"}`, want: "Same"},
		{name: "no text", output: `{"url":"https://i.redd.it/a.jpg","ext":"jpg"}`, want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, text, err := visual.ParseRedditYTDlpMedia([]byte(test.output))
			if err != nil {
				t.Fatal(err)
			}
			if text.String() != test.want {
				t.Errorf("text = %q, want %q", text.String(), test.want)
			}
		})
	}
}

func TestRedditGIFFromUnsupportedMediaURL(t *testing.T) {
	output := []byte("ERROR: Unsupported URL: https://www.reddit.com/media?url=https%3A%2F%2Fi.redd.it%2Fanimation.gif\n")
	item, ok := visual.RedditImageFromUnsupportedURL(output)
	if !ok {
		t.Fatal("RedditImageFromUnsupportedURL() found no media")
	}
	if item.Type != "gif" || item.URL != "https://i.redd.it/animation.gif" {
		t.Errorf("RedditImageFromUnsupportedURL() = %#v, want gif item", item)
	}
}

func TestParseRedditMediaGIF(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{name: "gif extension", output: `{"url":"https://i.redd.it/animation.gif","ext":"gif"}`},
		{name: "gif path only", output: `{"url":"https://i.redd.it/animation.gif"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, _, err := visual.ParseRedditYTDlpMedia([]byte(test.output))
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Type != "gif" {
				t.Fatalf("ParseRedditYTDlpMedia() = %#v, want one gif item", items)
			}
		})
	}
}

func TestParseRedditYTDlpMediaTextPost(t *testing.T) {
	// yt-dlp --ignore-no-formats-error output for a self post: no url, formats or entries.
	output := []byte(`{"id":"abc123","title":"What is your favourite book?","description":"Mine is Dune.","thumbnails":[]}`)
	items, text, err := visual.ParseRedditYTDlpMedia(output)
	if err != nil {
		t.Fatalf("ParseRedditYTDlpMedia() error: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("ParseRedditYTDlpMedia() items = %#v, want none", items)
	}
	if want := (visual.RedditText{Title: "What is your favourite book?", Body: "Mine is Dune."}); text != want {
		t.Errorf("ParseRedditYTDlpMedia() text = %#v, want %#v", text, want)
	}
}

func TestParseRedditYTDlpMediaNothingFound(t *testing.T) {
	if _, _, err := visual.ParseRedditYTDlpMedia([]byte(`{"id":"abc123"}`)); err == nil {
		t.Fatal("ParseRedditYTDlpMedia() with no media and no text returned no error")
	}
}

func TestParseRedditGalleryDL(t *testing.T) {
	output := []byte(`[
		[2, {"id": "abc123", "title": "My cats", "selftext": "Three of them", "num": 0}],
		[3, "https://i.redd.it/one.jpg", {"num": 1, "extension": "jpg"}],
		[3, "https://i.redd.it/two.png", {"num": 2, "extension": "png"}],
		[3, "https://i.redd.it/three.gif", {"num": 3, "extension": "gif"}],
		[3, "ytdl:https://v.redd.it/xyz/DASHPlaylist.mpd?a=1", {"num": 4}]
	]`)
	items, text, err := visual.ParseRedditGalleryDL(output)
	if err != nil {
		t.Fatalf("ParseRedditGalleryDL() error: %v", err)
	}
	want := []visual.RedditMediaItem{
		{URL: "https://i.redd.it/one.jpg", Type: "image"},
		{URL: "https://i.redd.it/two.png", Type: "image"},
		{URL: "https://i.redd.it/three.gif", Type: "gif"},
		{URL: "https://v.redd.it/xyz/DASHPlaylist.mpd?a=1", Type: "video"},
	}
	if len(items) != len(want) {
		t.Fatalf("ParseRedditGalleryDL() items = %#v, want %#v", items, want)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Errorf("item %d = %#v, want %#v", i, items[i], want[i])
		}
	}
	if want := (visual.RedditText{Title: "My cats", Body: "Three of them"}); text != want {
		t.Errorf("ParseRedditGalleryDL() text = %#v, want %#v", text, want)
	}
}

func TestParseRedditGalleryDLError(t *testing.T) {
	output := []byte(`[[-1, {"error": "AbortExtraction", "message": "blocked"}]]`)
	if _, _, err := visual.ParseRedditGalleryDL(output); err == nil {
		t.Fatal("ParseRedditGalleryDL() with an error message returned no error")
	}
}

func TestParseRedditGalleryDLTextAndLinkPosts(t *testing.T) {
	tests := []struct {
		name, output, wantText string
	}{
		{
			name:     "text post",
			output:   `[[2, {"title": "Question", "selftext": "Body text"}]]`,
			wantText: "Question\n\nBody text",
		},
		{
			name:     "link post",
			output:   `[[2, {"title": "News", "selftext": ""}], [6, "https://example.com/article", {}]]`,
			wantText: "News\n\nhttps://example.com/article",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, text, err := visual.ParseRedditGalleryDL([]byte(test.output))
			if err != nil || len(items) != 0 || text.String() != test.wantText {
				t.Fatalf("ParseRedditGalleryDL() = %#v, %q, %v; want no items, %q, nil", items, text.String(), err, test.wantText)
			}
		})
	}

	if _, _, err := visual.ParseRedditGalleryDL([]byte(`[[2, {"title": ""}]]`)); err == nil {
		t.Error("ParseRedditGalleryDL() with no media and no text returned no error")
	}
}

func TestIsRedditVideoPlaylist(t *testing.T) {
	tests := map[string]bool{
		"https://v.redd.it/abc/DASHPlaylist.mpd?a=1&v=1&f=sd": true,
		"https://v.redd.it/abc/HLSPlaylist.m3u8":              true,
		"https://v.redd.it/abc":                               false,
		"https://example.com/abc/DASHPlaylist.mpd":            false,
		"http://v.redd.it/abc/DASHPlaylist.mpd":               false,
	}
	for rawURL, want := range tests {
		if got := visual.IsRedditVideoPlaylist(rawURL); got != want {
			t.Errorf("IsRedditVideoPlaylist(%q) = %t, want %t", rawURL, got, want)
		}
	}
}
