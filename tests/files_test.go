package tests

import (
	"os"
	"path/filepath"
	"testing"

	"deezer-bot/helpers"
)

func TestFindFileWithExtension(t *testing.T) {
	root := t.TempDir()
	videoDir := filepath.Join(root, "profile")
	if err := os.Mkdir(videoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(videoDir, "post.mp4")
	if err := os.WriteFile(filepath.Join(videoDir, "post.jpg"), []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoPath, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := helpers.FindFileWithExtension(root, ".mp4")
	if err != nil {
		t.Fatalf("FindFileWithExtension() error = %v", err)
	}
	if got != videoPath {
		t.Errorf("FindFileWithExtension() = %q, want %q", got, videoPath)
	}
}

func TestFindFileWithExtensionReturnsErrorWhenMissing(t *testing.T) {
	if _, err := helpers.FindFileWithExtension(t.TempDir(), ".mp4"); err == nil {
		t.Fatal("FindFileWithExtension() error = nil, want missing-file error")
	}
}
