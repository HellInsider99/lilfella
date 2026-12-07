package tests

import (
	"testing"

	"lilfella/downloader/audio"
)

func TestDeezerTitleSearchTerm(t *testing.T) {
	if got := audio.DeezerTitleSearchTerm("Behemoth (Remix)"); got != `track:"Behemoth (Remix)"` {
		t.Fatalf("DeezerTitleSearchTerm() = %q", got)
	}
}
