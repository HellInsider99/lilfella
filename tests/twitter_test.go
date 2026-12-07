package tests

import (
	"encoding/json"
	"testing"

	"lilfella/downloader/visual"
)

func TestParseTwitterMediaPrefersExtendedTypes(t *testing.T) {
	payload := visual.TwitterResponse{
		MediaURLs: json.RawMessage(`["https://video.twimg.com/clip.mp4"]`),
		MediaExtended: []visual.TwitterMediaItem{
			{URL: "https://pbs.twimg.com/media/photo.jpg", Type: "image"},
			{URL: "https://video.twimg.com/clip.mp4", Type: "video"},
		},
	}

	got := visual.ParseTwitterMedia(payload)
	if len(got) != 2 {
		t.Fatalf("ParseTwitterMedia() returned %d items, want 2", len(got))
	}
	if got[0].Type != "image" || got[1].Type != "video" {
		t.Errorf("ParseTwitterMedia() types = %q, %q; want image, video", got[0].Type, got[1].Type)
	}
}

func TestParseTwitterMediaInfersLegacyURLs(t *testing.T) {
	payload := visual.TwitterResponse{
		MediaURLs: json.RawMessage(`[
			"https://pbs.twimg.com/media/photo.jpg?format=jpg&name=large",
			"https://video.twimg.com/ext_tw_video/123/pu/vid/avc1/720x1280/video.mp4"
		]`),
	}

	got := visual.ParseTwitterMedia(payload)
	if len(got) != 2 {
		t.Fatalf("ParseTwitterMedia() returned %d items, want 2", len(got))
	}
	if got[0].Type != "image" || got[1].Type != "video" {
		t.Errorf("ParseTwitterMedia() types = %q, %q; want image, video", got[0].Type, got[1].Type)
	}
}

func TestParseTwitterMediaSingleImage(t *testing.T) {
	payload := visual.TwitterResponse{MediaURL: "https://pbs.twimg.com/media/photo.jpg"}

	got := visual.ParseTwitterMedia(payload)
	if len(got) != 1 || got[0].Type != "image" {
		t.Fatalf("ParseTwitterMedia() = %#v, want one image", got)
	}
}

func TestCleanTweetText(t *testing.T) {
	tests := map[string]string{
		"Look at this https://t.co/AbC123":                    "Look at this",
		"Two pics https://t.co/one1 https://t.co/two2":        "Two pics",
		"Read https://t.co/link1 later":                       "Read https://t.co/link1 later",
		"https://t.co/onlyMedia":                              "",
		"No links here":                                       "No links here",
	}
	for input, want := range tests {
		if got := visual.CleanTweetText(input); got != want {
			t.Errorf("CleanTweetText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseTwitterMediaMarksGIFs(t *testing.T) {
	payload := visual.TwitterResponse{
		MediaExtended: []visual.TwitterMediaItem{
			{URL: "https://video.twimg.com/tweet_video/one.mp4", Type: "gif"},
			{URL: "https://video.twimg.com/tweet_video/two.mp4", Type: "animated_gif"},
		},
	}

	got := visual.ParseTwitterMedia(payload)
	if len(got) != 2 || got[0].Type != "gif" || got[1].Type != "gif" {
		t.Fatalf("ParseTwitterMedia() = %#v, want two gif items", got)
	}
}

func TestParseTwitterMediaInfersLegacyGIFURL(t *testing.T) {
	payload := visual.TwitterResponse{
		MediaURLs: json.RawMessage(`["https://video.twimg.com/tweet_video/abc.mp4"]`),
	}

	got := visual.ParseTwitterMedia(payload)
	if len(got) != 1 || got[0].Type != "gif" {
		t.Fatalf("ParseTwitterMedia() = %#v, want one gif item", got)
	}
}
