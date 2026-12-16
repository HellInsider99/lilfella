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

func redditPage(post string) []byte {
	return []byte(`[{"kind": "Listing", "data": {"children": [{"kind": "t3", "data": ` + post + `}]}},
		{"kind": "Listing", "data": {"children": []}}]`)
}

func TestParseRedditPostJSON(t *testing.T) {
	tests := []struct {
		name      string
		post      string
		wantItems []visual.RedditMediaItem
		wantText  visual.RedditText
	}{
		{
			name:      "image with title only",
			post:      `{"title": "Look at this", "selftext": "", "url": "https://i.redd.it/abc.jpeg", "is_self": false}`,
			wantItems: []visual.RedditMediaItem{{URL: "https://i.redd.it/abc.jpeg", Type: "image"}},
			wantText:  visual.RedditText{Title: "Look at this"},
		},
		{
			name: "gallery in order, with an animated item and escaped URLs",
			post: `{"title": "Cats &amp; dogs", "selftext": "Body", "url": "https://www.reddit.com/gallery/abc", "is_gallery": true,
				"gallery_data": {"items": [{"media_id": "two"}, {"media_id": "one"}, {"media_id": "anim"}, {"media_id": "gone"}]},
				"media_metadata": {
					"one": {"status": "valid", "e": "Image", "s": {"u": "https://preview.redd.it/one.jpg?width=1080&amp;s=x"}},
					"two": {"status": "valid", "e": "Image", "s": {"u": "https://preview.redd.it/two.png?width=640&amp;s=y"}},
					"anim": {"status": "valid", "e": "AnimatedImage", "s": {"gif": "https://i.redd.it/anim.gif", "mp4": "https://preview.redd.it/anim.gif?format=mp4&amp;s=z"}},
					"gone": {"status": "failed"}}}`,
			wantItems: []visual.RedditMediaItem{
				{URL: "https://i.redd.it/two.png", Type: "image"},
				{URL: "https://i.redd.it/one.jpg", Type: "image"},
				{URL: "https://preview.redd.it/anim.gif?format=mp4&s=z", Type: "gif"},
			},
			wantText: visual.RedditText{Title: "Cats & dogs", Body: "Body"},
		},
		{
			name: "video",
			post: `{"title": "Clip", "selftext": "", "url": "https://v.redd.it/vid", "is_video": true,
				"secure_media": {"reddit_video": {"dash_url": "https://v.redd.it/vid/DASHPlaylist.mpd?a=1&amp;v=1", "hls_url": "https://v.redd.it/vid/HLSPlaylist.m3u8"}}}`,
			wantItems: []visual.RedditMediaItem{{URL: "https://v.redd.it/vid/DASHPlaylist.mpd?a=1&v=1", Type: "video"}},
			wantText:  visual.RedditText{Title: "Clip"},
		},
		{
			name: "crosspost of a gallery",
			post: `{"title": "Crossposted", "selftext": "", "url": "/r/x/comments/orig/", "crosspost_parent_list": [{
				"title": "Original", "url": "https://www.reddit.com/gallery/orig",
				"gallery_data": {"items": [{"media_id": "a"}]},
				"media_metadata": {"a": {"status": "valid", "e": "Image", "s": {"u": "https://preview.redd.it/a.jpg?s=1"}}}}]}`,
			wantItems: []visual.RedditMediaItem{{URL: "https://i.redd.it/a.jpg", Type: "image"}},
			wantText:  visual.RedditText{Title: "Crossposted"},
		},
		{
			name:     "text post",
			post:     `{"title": "Question", "selftext": "A &lt; B", "url": "https://www.reddit.com/r/x/comments/q/question/", "is_self": true}`,
			wantText: visual.RedditText{Title: "Question", Body: "A < B"},
		},
		{
			name:     "link post",
			post:     `{"title": "News", "selftext": "", "url": "https://example.com/article?a=1&amp;b=2", "is_self": false}`,
			wantText: visual.RedditText{Title: "News", Body: "https://example.com/article?a=1&b=2"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, text, err := visual.ParseRedditPostJSON(redditPage(test.post))
			if err != nil {
				t.Fatalf("ParseRedditPostJSON() error: %v", err)
			}
			if len(items) != len(test.wantItems) {
				t.Fatalf("items = %#v, want %#v", items, test.wantItems)
			}
			for i := range items {
				if items[i] != test.wantItems[i] {
					t.Errorf("item %d = %#v, want %#v", i, items[i], test.wantItems[i])
				}
			}
			if text != test.wantText {
				t.Errorf("text = %#v, want %#v", text, test.wantText)
			}
		})
	}
}

func TestParseRedditPostJSONRejectsOtherPages(t *testing.T) {
	for _, page := range []string{`<html>blocked</html>`, `{"error": 403}`, `[]`, `[{"data": {"children": [{"kind": "t1", "data": {}}]}}]`} {
		if _, _, err := visual.ParseRedditPostJSON([]byte(page)); err == nil {
			t.Errorf("ParseRedditPostJSON(%q) returned no error", page)
		}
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
