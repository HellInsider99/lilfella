package tests

import (
	"os"
	"path/filepath"
	"testing"

	"deezer-bot/helpers"
)

func TestReadMetadataText(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"001.jpg":      "x",
		"000.bad.json": "not json",
		"001.jpg.json": `{"description": "  Hello from the post  ", "desc": "tiktok text", "num": 1}`,
		"002.mp4.json": `{"description": "second"}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got := helpers.ReadMetadataText(dir, "description"); got != "Hello from the post" {
		t.Errorf("ReadMetadataText(description) = %q, want %q", got, "Hello from the post")
	}
	if got := helpers.ReadMetadataText(dir, "desc", "description"); got != "tiktok text" {
		t.Errorf("ReadMetadataText(desc, description) = %q, want %q", got, "tiktok text")
	}
	if got := helpers.ReadMetadataText(dir, "title"); got != "" {
		t.Errorf("ReadMetadataText(missing key) = %q, want empty", got)
	}
	if got := helpers.ReadMetadataText(t.TempDir(), "description"); got != "" {
		t.Errorf("ReadMetadataText(empty dir) = %q, want empty", got)
	}
}
