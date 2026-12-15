package visual

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"lilfella/helpers"
)

type RedditMediaItem struct {
	URL  string
	Type string
}

var redditUnsupportedURLPattern = regexp.MustCompile(`(?i)Unsupported URL\s*:\s*(\S+)`)

func ValidateRedditURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse Reddit URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("unsupported Reddit URL scheme")
	}
	if parsed.User != nil || parsed.Port() != "" {
		return fmt.Errorf("invalid Reddit URL authority")
	}

	switch strings.ToLower(parsed.Hostname()) {
	case "reddit.com", "www.reddit.com", "old.reddit.com", "new.reddit.com":
		path := parsed.EscapedPath()
		if !strings.Contains(path, "/comments/") && !strings.Contains(path, "/gallery/") && !strings.Contains(path, "/s/") {
			return fmt.Errorf("Reddit post or gallery URL path not found")
		}
	case "redd.it":
		if strings.Trim(parsed.Path, "/") == "" {
			return fmt.Errorf("Reddit short-link code not found")
		}
	default:
		return fmt.Errorf("unsupported Reddit URL host")
	}
	return nil
}

// RedditMedia returns a Reddit post's media and its text: the title, followed
// by the body if the post has one ("" if unavailable).
func RedditMedia(rawURL string) ([]RedditMediaItem, string, error) {
	if err := ValidateRedditURL(rawURL); err != nil {
		return nil, "", err
	}
	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return nil, "", fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()

	// --ignore-no-formats-error makes yt-dlp return a text post's title and body
	// instead of failing with "No media found".
	args := append([]string{"--dump-single-json", "--no-warnings", "--skip-download", "--ignore-no-formats-error"}, cookiesArgs...)
	args = append(args, rawURL)
	output, err := helpers.RunTool("yt-dlp", args...)
	if err != nil {
		if media, ok := RedditImageFromUnsupportedURL(output); ok {
			return []RedditMediaItem{media}, "", nil
		}
		return nil, "", fmt.Errorf("inspect Reddit media with yt-dlp: %w: %s", err, output)
	}

	return ParseRedditYTDlpMedia(output)
}

func RedditImageFromUnsupportedURL(output []byte) (RedditMediaItem, bool) {
	match := redditUnsupportedURLPattern.FindSubmatch(output)
	if len(match) < 2 {
		return RedditMediaItem{}, false
	}
	wrapperURL, err := url.Parse(string(match[1]))
	if err != nil || (wrapperURL.Scheme != "https" && wrapperURL.Scheme != "http") ||
		wrapperURL.User != nil || wrapperURL.Port() != "" ||
		!strings.EqualFold(wrapperURL.Hostname(), "www.reddit.com") || wrapperURL.Path != "/media" {
		return RedditMediaItem{}, false
	}

	mediaURL := wrapperURL.Query().Get("url")
	parsedMediaURL, err := url.Parse(mediaURL)
	if err != nil || (parsedMediaURL.Scheme != "https" && parsedMediaURL.Scheme != "http") ||
		parsedMediaURL.User != nil || parsedMediaURL.Port() != "" {
		return RedditMediaItem{}, false
	}
	switch strings.ToLower(parsedMediaURL.Hostname()) {
	case "preview.redd.it", "i.redd.it":
	default:
		return RedditMediaItem{}, false
	}

	ext := strings.ToLower(filepath.Ext(parsedMediaURL.Path))
	switch ext {
	case ".gif":
		return RedditMediaItem{URL: mediaURL, Type: helpers.MediaGIF}, true
	case ".jpg", ".jpeg", ".png", ".webp":
		return RedditMediaItem{URL: mediaURL, Type: helpers.MediaImage}, true
	default:
		return RedditMediaItem{}, false
	}
}

type redditYTDlpEntry struct {
	URL               string             `json:"url"`
	Ext               string             `json:"ext"`
	Vcodec            string             `json:"vcodec"`
	Entries           []redditYTDlpEntry `json:"entries"`
	Formats           []redditYTDlpEntry `json:"formats"`
	RequestedFormats  []redditYTDlpEntry `json:"requested_formats"`
	RequestedDownload []redditYTDlpEntry `json:"requested_downloads"`
	Thumbnail         string             `json:"thumbnail"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
}

func ParseRedditYTDlpMedia(output []byte) ([]RedditMediaItem, string, error) {
	var data redditYTDlpEntry
	if err := json.Unmarshal(output, &data); err != nil {
		return nil, "", fmt.Errorf("decode yt-dlp Reddit metadata: %w", err)
	}

	items := make([]RedditMediaItem, 0, len(data.Entries)+1)
	seen := make(map[string]bool)
	collectRedditYTDlpMedia(data, &items, seen)

	text := redditPostText(data)
	if len(items) == 0 {
		// A text post: yt-dlp found the post but nothing to download.
		if text != "" && data.URL == "" && len(data.Formats) == 0 && len(data.Entries) == 0 {
			return nil, text, nil
		}
		return nil, "", fmt.Errorf("Reddit media URL not found")
	}
	return items, text, nil
}

// redditPostText joins the post title and body, skipping empty parts and a
// body that just repeats the title.
func redditPostText(entry redditYTDlpEntry) string {
	title := strings.TrimSpace(entry.Title)
	body := strings.TrimSpace(entry.Description)
	switch {
	case body == "" || body == title:
		return title
	case title == "":
		return body
	default:
		return title + "\n\n" + body
	}
}

func collectRedditYTDlpMedia(entry redditYTDlpEntry, items *[]RedditMediaItem, seen map[string]bool) {
	formats := append(entry.RequestedFormats, entry.RequestedDownload...)
	formats = append(formats, entry.Formats...)
	hasVideoFormat := false
	for _, format := range formats {
		if !isRedditYTDlpVideoFormat(format) {
			continue
		}
		hasVideoFormat = true
		rawMediaURL := strings.TrimSpace(format.URL)
		if rawMediaURL != "" && !isHTTPURL(rawMediaURL) {
			continue
		}
		key := rawMediaURL
		if key == "" {
			key = "video"
		}
		if !seen[key] {
			*items = append(*items, RedditMediaItem{URL: rawMediaURL, Type: helpers.MediaVideo})
			seen[key] = true
		}
		break
	}

	rawMediaURL := strings.TrimSpace(entry.URL)
	if rawMediaURL == "" && len(formats) == 0 {
		rawMediaURL = strings.TrimSpace(entry.Thumbnail)
	}
	if !hasVideoFormat && rawMediaURL != "" && isHTTPURL(rawMediaURL) && !seen[rawMediaURL] {
		*items = append(*items, RedditMediaItem{
			URL:  rawMediaURL,
			Type: inferRedditMediaType(entry),
		})
		seen[rawMediaURL] = true
	}

	for _, child := range entry.Entries {
		collectRedditYTDlpMedia(child, items, seen)
	}
}

func isRedditYTDlpVideoFormat(entry redditYTDlpEntry) bool {
	if entry.Vcodec != "" {
		return !strings.EqualFold(entry.Vcodec, "none")
	}

	ext := strings.ToLower(strings.TrimPrefix(entry.Ext, "."))
	switch ext {
	case "mp4", "webm", "mkv", "mov", "m3u8", "mpd":
		return true
	}

	parsed, err := url.Parse(entry.URL)
	return err == nil && strings.EqualFold(parsed.Hostname(), "v.redd.it")
}

func isHTTPURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http")
}

func inferRedditMediaType(entry redditYTDlpEntry) string {
	ext := strings.ToLower(strings.TrimPrefix(entry.Ext, "."))
	if ext == "gif" {
		return helpers.MediaGIF
	}
	if ext == "jpg" || ext == "jpeg" || ext == "png" || ext == "webp" {
		return helpers.MediaImage
	}
	if entry.Vcodec != "" && !strings.EqualFold(entry.Vcodec, "none") {
		return helpers.MediaVideo
	}
	if strings.HasPrefix(strings.ToLower(entry.URL), "http") {
		parsed, err := url.Parse(entry.URL)
		if err == nil {
			host := strings.ToLower(parsed.Hostname())
			pathExt := strings.ToLower(strings.TrimPrefix(filepath.Ext(parsed.Path), "."))
			if pathExt == "gif" {
				return helpers.MediaGIF
			}
			if host == "i.redd.it" || pathExt == "jpg" || pathExt == "jpeg" || pathExt == "png" || pathExt == "webp" {
				return helpers.MediaImage
			}
			if pathExt == "mp4" || pathExt == "webm" || pathExt == "m3u8" {
				return helpers.MediaVideo
			}
		}
	}
	return helpers.MediaVideo
}

func RedditVideo(rawURL string) (string, func(), error) {
	if err := ValidateRedditURL(rawURL); err != nil {
		return "", func() {}, err
	}

	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return "", func() {}, fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()
	tempDir, err := os.MkdirTemp("", "lilfella-reddit-")
	if err != nil {
		return "", func() {}, fmt.Errorf("create Reddit temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	outputPattern := filepath.Join(tempDir, "%(id)s.%(ext)s")

	args := append([]string{"-f", "bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best", "-o", outputPattern}, helpers.FFmpegLocationArgs()...)
	args = append(args, "--merge-output-format", "mp4")
	args = append(args, cookiesArgs...)
	args = append(args, rawURL)
	if output, err := helpers.RunTool("yt-dlp", args...); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("run yt-dlp for Reddit video: %w: %s", err, output)
	}

	videoPath, err := helpers.FindFileWithExtension(tempDir, ".mp4")
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	videoPath, compressionCleanup, err := helpers.FitVideoToTelegramLimit(videoPath)
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	return videoPath, func() {
		compressionCleanup()
		cleanup()
	}, nil
}
