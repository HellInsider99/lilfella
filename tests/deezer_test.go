package tests

import (
	"testing"

	"deezer-bot/downloader/audio"
)

func TestDeezerTitleSearchTerm(t *testing.T) {
	if got := audio.DeezerTitleSearchTerm("Behemoth (Remix)"); got != `track:"Behemoth (Remix)"` {
		t.Fatalf("DeezerTitleSearchTerm() = %q", got)
	}
}
