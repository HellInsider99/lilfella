package tests

import (
	"errors"
	"testing"

	"lilfella/downloader/audio"
)

func TestSelectYouTubeAlternatives(t *testing.T) {
	track := audio.Track{Title: "Clubbed To Death (Kurayamino Variation)", Artist: "Rob Dougan", DurationMs: 242_000}
	entries := []audio.YouTubeSearchEntry{
		{ID: "blocked", Title: "Clubbed To Death (Kurayamino Variation)", Channel: "Rob Dougan - Topic", Duration: 242},
		{ID: "toolong", Title: "Rob Dougan - Clubbed to Death (Kurayamino Variation)", Channel: "TheHopLounge", Duration: 451},
		{ID: "topic", Title: `Clubbed to Death (from "The Matrix")`, Channel: "Robert D - Topic", Duration: 244},
		{ID: "cover", Title: "Clubbed to Death", Channel: "Maxence Cyrin - Topic", Duration: 244},
		{ID: "fan", Title: "Rob Dougan - Clubbed to Death", Channel: "Somebody", Duration: 243},
	}
	got := audio.SelectYouTubeAlternatives(track, "blocked", entries)
	if len(got) != 2 || got[0].URL != "https://music.youtube.com/watch?v=topic" || got[1].URL != "https://music.youtube.com/watch?v=fan" {
		t.Errorf("SelectYouTubeAlternatives() = %+v, want topic and fan", got)
	}
}

func TestIsYouTubeUnavailable(t *testing.T) {
	for message, want := range map[string]bool{
		"ERROR: [youtube] x: Video unavailable. This video is not available":                           true,
		"ERROR: [youtube] x: The uploader has not made this video available in your country":           true,
		"ERROR: [youtube] x: Sign in to confirm you're not a bot":                                      false,
		"ERROR: [youtube] x: Requested format is not available. Use --list-formats for a list of them": false,
	} {
		if got := audio.IsYouTubeUnavailable(errors.New(message)); got != want {
			t.Errorf("IsYouTubeUnavailable(%q) = %t, want %t", message, got, want)
		}
	}
}
