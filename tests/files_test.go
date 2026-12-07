package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"lilfella/helpers"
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

func TestRemoteFileSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/animation.gif":
			w.Header().Set("Content-Length", "25000000")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	if size, ok := helpers.RemoteFileSize(server.URL + "/animation.gif"); !ok || size != 25_000_000 {
		t.Errorf("RemoteFileSize(existing file) = %d, %t; want 25000000, true", size, ok)
	}
	if _, ok := helpers.RemoteFileSize(server.URL + "/missing.gif"); ok {
		t.Error("RemoteFileSize(missing file) ok = true, want false")
	}
}
