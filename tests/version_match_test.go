package tests

import (
	"testing"

	"lilfella/downloader/audio"
)

func TestFindVersionMatch(t *testing.T) {
	tests := []struct {
		name, title, resultTitle, resultArtist string
		resultMs                               int
		want                                   bool
	}{
		{"label only in the original", "Clubbed To Death (Kurayamino Variation)", "Clubbed to Death", "Rob Dougan", 244_613, true},
		{"label only in the result", "Clubbed to Death", "Clubbed to Death - Remastered 2011", "Rob Dougan", 242_000, true},
		{"original mix", "Song", "Song (Original Mix)", "Rob Dougan", 242_000, true},
		{"other length", "Clubbed To Death (Kurayamino Variation)", "Clubbed to Death", "Rob Dougan", 447_427, false},
		{"other artist", "Clubbed To Death (Kurayamino Variation)", "Clubbed to Death", "Maxence Cyrin", 244_613, false},
		{"other song", "Clubbed To Death (Kurayamino Variation)", "Furious Angels", "Rob Dougan", 242_000, false},
		{"shortened artist and film label", "Clubbed To Death (Kurayamino Variation)", `Clubbed to Death (From "The Matrix")`, "Robert D.", 244_107, true},
		{"film label without brackets", "Clubbed To Death (Kurayamino Variation)", `Clubbed to Death - From "The Matrix"`, "Robert D.", 243_073, true},
		{"only one word of the artist fits", "Song", "Song", "Rob Smith", 242_000, false},
		{"one-word artist", "Song", "Song", "Rob", 242_000, false},
		{"live from", "Song", "Song (Live from Paris)", "Rob Dougan", 242_000, false},
		{"live", "Song (Live at Wembley)", "Song", "Rob Dougan", 242_000, false},
		{"remix", "Song", "Song (Someone Remix)", "Rob Dougan", 242_000, false},
		{"Cyrillic label", "Пісня (Наживо)", "Пісня", "Rob Dougan", 242_000, false},
		{"two different labels", "Song (Day Version)", "Song (Night Version)", "Rob Dougan", 242_000, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			results := []audio.TrackResult{{Title: test.resultTitle, Artist: test.resultArtist, DurationMs: test.resultMs, URL: "https://example.com/x"}}
			match := audio.FindVersionMatch(242_000, audio.CleanTrackTitle(test.title), "rob dougan", results)
			if (match != nil) != test.want {
				t.Errorf("FindVersionMatch(%q, %q) = %v, want match %t", test.title, test.resultTitle, match, test.want)
			}
		})
	}
}

// The results Spotify gave for a YouTube link that was reported as not found.
func TestSourceMatchFindsTrackWithoutVersionLabel(t *testing.T) {
	results := []audio.TrackResult{
		{Title: "Clubbed to Death", Artist: "Rob Dougan", DurationMs: 244_613, URL: "https://example.com/right"},
		{Title: "Clubbed To Death", Artist: "URock", DurationMs: 447_982, URL: "https://example.com/wrong"},
	}
	for _, source := range []string{"YouTube Music", "Deezer"} {
		match := audio.FindBestMatchForSource(242_000, "clubbed to death (kurayamino variation)", "rob dougan", source, results)
		if match == nil || match.URL != "https://example.com/right" {
			t.Errorf("FindBestMatchForSource(source %s) = %v, want the Rob Dougan track", source, match)
		}
		match = audio.FindBestAppleMusicMatchForSource(242_000, "clubbed to death (kurayamino variation)", "rob dougan", source, results)
		if match == nil || match.URL != "https://example.com/right" {
			t.Errorf("FindBestAppleMusicMatchForSource(source %s) = %v, want the Rob Dougan track", source, match)
		}
	}
}
