package visual

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"lilfella/helpers"
)

// youTubeVideoFormat is yt-dlp's format choice for YouTube videos.
const youTubeVideoFormat = "bestvideo[ext=mp4][vcodec^=avc1]+bestaudio[ext=m4a]/bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best"

// YouTubeVideo downloads a YouTube video (Shorts) with yt-dlp and returns its
// path and title ("" if unavailable).
func YouTubeVideo(rawURL string) (string, string, func(), error) {
	startedAt := time.Now()
	log.Printf("downloader: YouTube video download started")
	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return "", "", func() {}, fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()
	tempDir, err := os.MkdirTemp("", "lilfella-youtube-video-")
	if err != nil {
		log.Printf("downloader: create YouTube video temp directory failed: %v", err)
		return "", "", func() {}, fmt.Errorf("create YouTube temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	outputPattern := filepath.Join(tempDir, "%(id)s.%(ext)s")

	// H.264 (avc1) comes first: YouTube's best mp4 is often AV1 or 10-bit HDR,
	// which Telegram's macOS app can't play. YouTube's H.264 goes up to 1080p.
	args := append([]string{"-f", youTubeVideoFormat, "-o", outputPattern, "--write-info-json"}, helpers.FFmpegLocationArgs()...)
	args = append(args, cookiesArgs...)
	args = append(args, rawURL)
	if output, err := helpers.RunTool("yt-dlp", args...); err != nil {
		cleanup()
		log.Printf("downloader: yt-dlp video command failed after %s: %v; output: %s", time.Since(startedAt).Round(time.Millisecond), err, output)
		return "", "", func() {}, fmt.Errorf("run yt-dlp for video: %w: %s", err, output)
	}

	// A Short's title is its visible text; the description is usually tags and links.
	title := helpers.ReadMetadataText(tempDir, "title")
	videoPath, err := helpers.FindFileWithExtension(tempDir, ".mp4")
	if err != nil {
		cleanup()
		log.Printf("downloader: YouTube video file lookup failed after %s: %v", time.Since(startedAt).Round(time.Millisecond), err)
		return "", "", func() {}, err
	}
	videoPath, compressionCleanup, err := helpers.FitVideoToTelegramLimit(videoPath)
	if err != nil {
		cleanup()
		log.Printf("downloader: YouTube video file validation failed after %s: %v", time.Since(startedAt).Round(time.Millisecond), err)
		return "", "", func() {}, err
	}
	info, err := os.Stat(videoPath)
	if err != nil {
		compressionCleanup()
		cleanup()
		log.Printf("downloader: stat YouTube video file failed: %v", err)
		return "", "", func() {}, fmt.Errorf("stat downloaded video file: %w", err)
	}
	log.Printf("downloader: YouTube video download succeeded after %s: size_bytes=%d", time.Since(startedAt).Round(time.Millisecond), info.Size())
	return videoPath, title, func() {
		compressionCleanup()
		cleanup()
	}, nil
}
