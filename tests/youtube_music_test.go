package tests

import (
	"testing"

	"lilfella/downloader/audio"
)

func TestParseYouTubeTrackName(t *testing.T) {
	tests := []struct {
		name       string
		rawTitle   string
		fallback   string
		wantTitle  string
		wantArtist string
	}{
		{name: "middle dot", rawTitle: "Track Name · Artist Name", wantTitle: "Track Name", wantArtist: "Artist Name"},
		{name: "hyphen", rawTitle: "Track Name - Artist Name", wantTitle: "Track Name", wantArtist: "Artist Name"},
		{name: "oembed fallback", rawTitle: "Track Name", fallback: "Artist Name", wantTitle: "Track Name", wantArtist: "Artist Name"},
		{name: "fallback artist overrides release suffix", rawTitle: "Behemoth (Remix) - Release", fallback: "Gost & Perturbator", wantTitle: "Behemoth (Remix)", wantArtist: "Gost & Perturbator"},
		{name: "artist on left", rawTitle: "Artist Name - Track Name", fallback: "Artist Name", wantTitle: "Track Name", wantArtist: "Artist Name"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotTitle, gotArtist := audio.ParseYouTubeTrackName(test.rawTitle, test.fallback)
			if gotTitle != test.wantTitle || gotArtist != test.wantArtist {
				t.Fatalf("ParseYouTubeTrackName() = %q, %q; want %q, %q", gotTitle, gotArtist, test.wantTitle, test.wantArtist)
			}
		})
	}
}

func TestYouTubeTrackMetadataIsCleaned(t *testing.T) {
	title, artist := audio.ParseYouTubeTrackName("Track Name (Official Video) · Artist Name - Topic", "")
	if got := audio.CleanTrackTitle(title); got != "track name" {
		t.Fatalf("CleanTrackTitle() = %q, want %q", got, "track name")
	}
	if got := audio.CleanArtistName(artist); got != "artist name" {
		t.Fatalf("CleanArtistName() = %q, want %q", got, "artist name")
	}
}

func TestExtractYouTubeVideoID(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "watch", url: "https://www.youtube.com/watch?v=dQw4w9WgXcQ", want: "dQw4w9WgXcQ"},
		{name: "short", url: "https://youtu.be/dQw4w9WgXcQ", want: "dQw4w9WgXcQ"},
		{name: "music", url: "https://music.youtube.com/watch?v=dQw4w9WgXcQ", want: "dQw4w9WgXcQ"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := audio.ExtractYouTubeVideoID(test.url)
			if err != nil || got != test.want {
				t.Fatalf("ExtractYouTubeVideoID() = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestYouTubeArtistLooksSuspicious(t *testing.T) {
	for _, artist := range []string{"Release", "Provided to YouTube", "Official Audio"} {
		if !audio.YouTubeArtistLooksSuspicious(artist) {
			t.Errorf("YouTubeArtistLooksSuspicious(%q) = false, want true", artist)
		}
	}
	if audio.YouTubeArtistLooksSuspicious("Gost & Perturbator") {
		t.Error("YouTubeArtistLooksSuspicious(valid artist) = true, want false")
	}
	if audio.YouTubeArtistLooksSuspicious("Gost - Topic") {
		t.Error("YouTubeArtistLooksSuspicious(Topic channel) = true, want false")
	}
}

func TestCleanYouTubeArtistName(t *testing.T) {
	tests := map[string]string{
		"Gost - Topic":               "Gost",
		"Release - Gost":             "Gost",
		"Release - Topic":            "Release",
		"Gost & Perturbator - Topic": "Gost & Perturbator",
	}
	for input, want := range tests {
		if got := audio.CleanYouTubeArtistName(input); got != want {
			t.Errorf("CleanYouTubeArtistName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseYouTubeDuration(t *testing.T) {
	got, err := audio.ParseYouTubeDuration("PT1H2M3S")
	if err != nil {
		t.Fatalf("ParseYouTubeDuration() error = %v", err)
	}
	if got != 3723000 {
		t.Fatalf("ParseYouTubeDuration() = %d, want 3723000", got)
	}
}

func TestFindBestYouTubeMatch(t *testing.T) {
	results := []audio.TrackResult{
		{Title: "Artist Name - Track Name (Official Video)", DurationMs: 202000, URL: "https://example.com/video"},
		{Title: "Track Name", DurationMs: 206001, URL: "https://example.com/too-long"},
	}

	match := audio.FindBestYouTubeMatch(200000, "track name", results)
	if match == nil || match.URL != "https://example.com/video" {
		t.Fatalf("FindBestYouTubeMatch() = %#v, want first result", match)
	}

	if match := audio.FindBestYouTubeMatch(200000, "track name", []audio.TrackResult{{Title: "Artist Name - Different Track", DurationMs: 200000}}); match != nil {
		t.Fatalf("FindBestYouTubeMatch() = %#v, want nil for title mismatch", match)
	}
}

func TestFindBestYouTubeMatchSkipsDurationMismatch(t *testing.T) {
	results := []audio.TrackResult{
		{Title: "Track Name (Official Video)", DurationMs: 260000, URL: "https://example.com/music-video"},
		{Title: "Track Name", DurationMs: 201000, URL: "https://example.com/audio"},
	}

	match := audio.FindBestYouTubeMatch(200000, "track name", results)
	if match == nil || match.URL != "https://example.com/audio" {
		t.Fatalf("FindBestYouTubeMatch() = %#v, want the result within 10 seconds", match)
	}
}

func TestFindBestYouTubeMatchSkipsDurationCheckWhenUnknown(t *testing.T) {
	results := []audio.TrackResult{{Title: "Track Name", DurationMs: 260000, URL: "https://example.com/video"}}

	if match := audio.FindBestYouTubeMatch(0, "track name", results); match == nil {
		t.Fatal("FindBestYouTubeMatch() = nil, want match when the original duration is unknown")
	}
}
