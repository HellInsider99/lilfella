package tests

import (
	"testing"

	"lilfella/downloader/audio"
)

func TestAppleMusicTrackID(t *testing.T) {
	got, err := audio.AppleMusicTrackID("https://music.apple.com/us/album/example/123456789?i=987654321")
	if err != nil {
		t.Fatalf("AppleMusicTrackID() error = %v", err)
	}
	if got != "987654321" {
		t.Fatalf("AppleMusicTrackID() = %q, want %q", got, "987654321")
	}
}

func TestAppleMusicTrackIDRequiresQueryParameter(t *testing.T) {
	if _, err := audio.AppleMusicTrackID("https://music.apple.com/us/album/example/123456789"); err == nil {
		t.Fatal("AppleMusicTrackID() error = nil, want missing i parameter error")
	}
}

func TestAppleMusicSearchUsesTrackValidation(t *testing.T) {
	platform := audio.NewAppleMusicPlatform()
	results := []audio.TrackResult{
		{Title: "Song", Artist: "Artist", DurationMs: 200000, URL: "https://music.apple.com/song"},
		{Title: "Wrong Song", Artist: "Artist", DurationMs: 200000, URL: "https://music.apple.com/wrong"},
	}
	match := audio.FindBestMatch(200000, "song", "artist", results)
	if match == nil || match.URL != "https://music.apple.com/song" {
		t.Fatalf("FindBestMatch() = %#v, want Apple Music candidate", match)
	}
	if platform.Name() != "Apple Music" {
		t.Fatalf("Apple Music platform name = %q", platform.Name())
	}
}

func TestFindBestAppleMusicMatchAllowsFifteenSecondDifference(t *testing.T) {
	results := []audio.TrackResult{{
		Title:      "Song",
		Artist:     "Artist",
		DurationMs: 215000,
		URL:        "https://music.apple.com/song",
	}}

	match := audio.FindBestAppleMusicMatch(200000, "song", "artist", results)
	if match == nil {
		t.Fatal("FindBestAppleMusicMatch() = nil, want match at 15-second boundary")
	}
}

func TestFindBestAppleMusicMatchIgnoresMissingDuration(t *testing.T) {
	results := []audio.TrackResult{{
		Title:      "Song",
		Artist:     "Artist",
		DurationMs: 0,
		URL:        "https://music.apple.com/song",
	}}

	match := audio.FindBestAppleMusicMatch(200000, "song", "artist", results)
	if match == nil {
		t.Fatal("FindBestAppleMusicMatch() = nil, want match when result duration is missing")
	}
}

func TestFindBestAppleMusicMatchRejectsOverFifteenSeconds(t *testing.T) {
	results := []audio.TrackResult{{
		Title:      "Song",
		Artist:     "Artist",
		DurationMs: 215001,
	}}

	if match := audio.FindBestAppleMusicMatch(200000, "song", "artist", results); match != nil {
		t.Fatalf("FindBestAppleMusicMatch() = %#v, want nil beyond 15-second tolerance", match)
	}
}

func TestFindBestAppleMusicMatchForcesStrongTextMatchPastDuration(t *testing.T) {
	results := []audio.TrackResult{{
		Title:      "Song",
		Artist:     "Artist",
		DurationMs: 300000,
		URL:        "https://music.apple.com/song",
	}}

	match := audio.FindBestAppleMusicMatch(200000, "song", "artist", results)
	if match == nil || match.URL != "https://music.apple.com/song" {
		t.Fatalf("FindBestAppleMusicMatch() = %#v, want forced strong-text match", match)
	}
}

func TestFindBestAppleMusicMatchRejectsStrongTextWithoutURL(t *testing.T) {
	results := []audio.TrackResult{{Title: "Song", Artist: "Artist", DurationMs: 200000}}
	if match := audio.FindBestAppleMusicMatch(200000, "song", "artist", results); match != nil {
		t.Fatalf("FindBestAppleMusicMatch() = %#v, want nil without trackViewUrl", match)
	}
}

func TestFindBestAppleMusicMatchForSourceRejectsYouTubeDurationMismatch(t *testing.T) {
	results := []audio.TrackResult{
		{Title: "Song", Artist: "Different Artist", DurationMs: 230000, URL: "https://music.apple.com/too-long"},
		{Title: "Song", Artist: "Different Artist", DurationMs: 210000, URL: "https://music.apple.com/song"},
	}

	match := audio.FindBestAppleMusicMatchForSource(200000, "song", "original artist", "YouTube Music", results)
	if match == nil || match.URL != "https://music.apple.com/song" {
		t.Fatalf("FindBestAppleMusicMatchForSource() = %#v, want the result within 15 seconds", match)
	}
}
