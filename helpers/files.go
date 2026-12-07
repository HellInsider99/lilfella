package helpers

import (
	"fmt"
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
