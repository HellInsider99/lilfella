package audio

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"lilfella/helpers"
)

const (
	// telegramAudioThumbnailMaxSize and telegramThumbnailMaxSide are Telegram's
	// thumbnail limits.
	telegramAudioThumbnailMaxSize = 200_000
	telegramThumbnailMaxSide      = 320
	// audioCoverEmbedSide is the largest side of the cover embedded in the mp3.
	audioCoverEmbedSide = 720
	// youTubeThumbnailMaxBytes caps a downloaded YouTube thumbnail.
	youTubeThumbnailMaxBytes = 5_000_000
)

func YouTubeAudio(rawURL string) (string, func(), error) {
	startedAt := time.Now()
	log.Printf("downloader: YouTube audio download started")
	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return "", func() {}, fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()
	tempDir, err := os.MkdirTemp("", "lilfella-youtube-audio-")
	if err != nil {
		log.Printf("downloader: create YouTube audio temp directory failed: %v", err)
		return "", func() {}, fmt.Errorf("create YouTube audio temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	outputPattern := filepath.Join(tempDir, "%(title)s.%(ext)s")

	args := append([]string{"-x", "--audio-format", "mp3", "-o", outputPattern}, helpers.FFmpegLocationArgs()...)
	args = append(args, cookiesArgs...)
	args = append(args, rawURL)
	if output, err := helpers.RunTool("yt-dlp", args...); err != nil {
		cleanup()
		log.Printf("downloader: yt-dlp audio command failed after %s: %v; output: %s", time.Since(startedAt).Round(time.Millisecond), err, output)
		return "", func() {}, fmt.Errorf("run yt-dlp for audio: %w: %s", err, output)
	}

	audioPath, err := helpers.FindFileWithExtension(tempDir, ".mp3")
	if err != nil {
		cleanup()
		log.Printf("downloader: YouTube audio file lookup failed after %s: %v", time.Since(startedAt).Round(time.Millisecond), err)
		return "", func() {}, err
	}
	if err := helpers.CheckFileSize(audioPath); err != nil {
		cleanup()
		log.Printf("downloader: YouTube audio file validation failed after %s: %v", time.Since(startedAt).Round(time.Millisecond), err)
		return "", func() {}, err
	}
	info, err := os.Stat(audioPath)
	if err != nil {
		cleanup()
		log.Printf("downloader: stat YouTube audio file failed: %v", err)
		return "", func() {}, fmt.Errorf("stat downloaded audio file: %w", err)
	}
	log.Printf("downloader: YouTube audio download succeeded after %s: size_bytes=%d", time.Since(startedAt).Round(time.Millisecond), info.Size())
	return audioPath, cleanup, nil
}

// youTubeThumbnailNames are YouTube's thumbnail files, largest first. Not every
// video has maxresdefault, so the next one is tried when it's missing.
var youTubeThumbnailNames = []string{"maxresdefault.jpg", "hqdefault.jpg", "mqdefault.jpg"}

// AudioCover holds the two square covers made for a track.
type AudioCover struct {
	// EmbedPath is the larger cover, to embed in the mp3.
	EmbedPath string
	// ThumbnailPath fits Telegram's thumbnail limits: 320x320 and 200 KB.
	ThumbnailPath string
}

// YouTubeAudioCover downloads the largest thumbnail YouTube has for videoID and
// cuts square covers from it. The caller must call cleanup once they're used.
func YouTubeAudioCover(videoID string) (AudioCover, func(), error) {
	tempDir, err := os.MkdirTemp("", "lilfella-audio-cover-")
	if err != nil {
		return AudioCover{}, func() {}, fmt.Errorf("create audio cover temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }

	sourcePath := filepath.Join(tempDir, "source.jpg")
	if err := downloadYouTubeThumbnail(videoID, sourcePath); err != nil {
		cleanup()
		return AudioCover{}, func() {}, err
	}
	cover := AudioCover{
		EmbedPath:     filepath.Join(tempDir, "cover.jpg"),
		ThumbnailPath: filepath.Join(tempDir, "thumbnail.jpg"),
	}
	if err := helpers.SquareCover(sourcePath, cover.EmbedPath, audioCoverEmbedSide, 0); err != nil {
		cleanup()
		return AudioCover{}, func() {}, err
	}
	if err := helpers.SquareCover(sourcePath, cover.ThumbnailPath, telegramThumbnailMaxSide, telegramAudioThumbnailMaxSize); err != nil {
		cleanup()
		return AudioCover{}, func() {}, err
	}
	return cover, cleanup, nil
}

// downloadYouTubeThumbnail saves the first thumbnail in youTubeThumbnailNames
// that YouTube has for videoID to path.
func downloadYouTubeThumbnail(videoID, path string) error {
	client := &http.Client{Timeout: 15 * time.Second}
	var lastErr error
	for _, name := range youTubeThumbnailNames {
		response, err := client.Get("https://img.youtube.com/vi/" + videoID + "/" + name)
		if err != nil {
			lastErr = fmt.Errorf("request YouTube thumbnail %s: %w", name, err)
			continue
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			lastErr = fmt.Errorf("YouTube thumbnail %s returned %s", name, response.Status)
			continue
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, youTubeThumbnailMaxBytes))
		response.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("read YouTube thumbnail %s: %w", name, err)
			continue
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			return fmt.Errorf("save YouTube thumbnail: %w", err)
		}
		return nil
	}
	return lastErr
}
