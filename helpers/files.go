package helpers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

// FindFileWithExtension returns the first file under root whose name ends in
// extension, such as ".mp4" or ".mp3".
func FindFileWithExtension(root, extension string) (string, error) {
	var found string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && filepath.Ext(path) == extension {
			found = path
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("scan downloaded media: %w", err)
	}
	if found == "" {
		return "", fmt.Errorf("downloaded video file not found")
	}
	return found, nil
}

// RemoteFileSize asks the server for the size of the file at fileURL, in bytes,
// without downloading it. It returns false if the server doesn't say.
func RemoteFileSize(fileURL string) (int64, bool) {
	response, err := HTTPClient.Head(fileURL)
	if err != nil {
		return 0, false
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength <= 0 {
		return 0, false
	}
	return response.ContentLength, true
}
