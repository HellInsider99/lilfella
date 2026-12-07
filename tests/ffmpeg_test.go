package tests

import (
	"os"
	"path/filepath"
	"testing"

	"deezer-bot/helpers"
)

func TestFitVideoToTelegramLimitLeavesSmallFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.mp4")
	if err := os.WriteFile(path, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}

	got, cleanup, err := helpers.FitVideoToTelegramLimit(path)
	if err != nil {
		t.Fatalf("FitVideoToTelegramLimit() error = %v", err)
	}
	defer cleanup()
	if got != path {
		t.Errorf("FitVideoToTelegramLimit() path = %q, want %q", got, path)
	}
}

func TestTelegramVideoBitrate(t *testing.T) {
	bitrate, err := helpers.TelegramVideoBitrate(60)
	if err != nil {
		t.Fatalf("TelegramVideoBitrate(60) error = %v", err)
	}
	if bitrate < helpers.TelegramVideoMinimumBitrate {
		t.Errorf("TelegramVideoBitrate(60) = %d, want at least %d", bitrate, helpers.TelegramVideoMinimumBitrate)
	}

	if _, err := helpers.TelegramVideoBitrate(7_000); err == nil {
		t.Fatal("TelegramVideoBitrate(7000) error = nil, want too-long-video error")
	}
}
