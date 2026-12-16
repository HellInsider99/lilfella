package visual

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path"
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

// ErrRedditRateLimited means Reddit refused a request with HTTP 429. Reddit
// then blocks the server's requests for a few minutes, so trying another tool
// right away only waits out the same block.
var ErrRedditRateLimited = errors.New("Reddit rate limit reached")

var redditRateLimitPattern = regexp.MustCompile(`HTTP Error 429|Too Many Requests`)

// RedditMedia returns a Reddit post's media and its title and body (for a link
// post, the body ends with the link).
//
// Reddit limits how often the server may ask for posts, so each post is read
// with a single request through gallery-dl. yt-dlp, which makes about three
// requests per post and can't read galleries, is only a fallback.
func RedditMedia(rawURL string) ([]RedditMediaItem, RedditText, error) {
	if err := ValidateRedditURL(rawURL); err != nil {
		return nil, RedditText{}, err
	}
	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return nil, RedditText{}, fmt.Errorf("configure Reddit cookies: %w", err)
	}
	defer cleanupCookies()

	items, text, galleryErr := redditGalleryDLMedia(rawURL, cookiesArgs)
	if galleryErr == nil {
		return items, text, nil
	}
	if errors.Is(galleryErr, ErrRedditRateLimited) {
		return nil, RedditText{}, galleryErr
	}
	log.Printf("Reddit post not read with gallery-dl; trying yt-dlp: %v", galleryErr)

	items, text, ytErr := redditYtDlpMedia(rawURL, cookiesArgs)
	if ytErr != nil {
		if errors.Is(ytErr, ErrRedditRateLimited) {
			return nil, RedditText{}, ytErr
		}
		return nil, RedditText{}, fmt.Errorf("gallery-dl: %v; yt-dlp fallback: %w", galleryErr, ytErr)
	}
	return items, text, nil
}

func redditYtDlpMedia(rawURL string, cookiesArgs []string) ([]RedditMediaItem, RedditText, error) {
	// --ignore-no-formats-error makes yt-dlp return a text post's title and body
	// instead of failing with "No media found".
	args := append([]string{"--dump-single-json", "--no-warnings", "--skip-download", "--ignore-no-formats-error"}, cookiesArgs...)
	args = append(args, rawURL)
	output, err := helpers.RunTool("yt-dlp", args...)
	if err != nil {
		if media, ok := RedditImageFromUnsupportedURL(output); ok {
			return []RedditMediaItem{media}, RedditText{}, nil
		}
		if redditRateLimitPattern.Match(output) {
			return nil, RedditText{}, fmt.Errorf("%w: yt-dlp: %s", ErrRedditRateLimited, lastBytes(output, 300))
		}
		return nil, RedditText{}, fmt.Errorf("inspect Reddit media with yt-dlp: %w: %s", err, output)
	}
	return ParseRedditYTDlpMedia(output)
}

// redditGalleryDLRateLimitLog is what gallery-dl prints before it waits,
// often for minutes, for Reddit's rate limit to reset.
const redditGalleryDLRateLimitLog = "rate limit"

// redditGalleryDLMedia reads a post with gallery-dl, without downloading
// anything.
func redditGalleryDLMedia(rawURL string, cookiesArgs []string) ([]RedditMediaItem, RedditText, error) {
	// --verbose puts gallery-dl's requests and warnings on stderr, which go into
	// the error if the post can't be read.
	args := append([]string{"--dump-json", "--verbose"}, cookiesArgs...)
	args = append(args, rawURL)
	output, logs, err := helpers.RunToolSplit(redditGalleryDLRateLimitLog, "gallery-dl", args...)
	if errors.Is(err, helpers.ErrToolStopOutput) || redditRateLimitPattern.Match(output) {
		return nil, RedditText{}, fmt.Errorf("%w: gallery-dl: %s", ErrRedditRateLimited, lastBytes(logs, 500))
	}
	if err != nil {
		return nil, RedditText{}, fmt.Errorf("run gallery-dl: %w: %s", err, lastBytes(logs, 2000))
	}
	items, text, err := ParseRedditGalleryDL(output)
	if err != nil {
		return nil, RedditText{}, fmt.Errorf("%w; output: %s; log: %s", err, lastBytes(output, 500), lastBytes(logs, 2000))
	}
	return items, text, nil
}

// lastBytes returns the end of data, at most limit bytes, for error messages.
func lastBytes(data []byte, limit int) string {
	if len(data) > limit {
		data = data[len(data)-limit:]
	}
	return strings.TrimSpace(string(data))
}

// ParseRedditGalleryDL reads gallery-dl --dump-json output for a Reddit post:
// a list of messages, [2, post] for the post, [3, url, post] for each file and
// [6, url, post] for a link it would hand to another extractor. Videos are
// "ytdl:" links to their DASH playlist on v.redd.it, returned without the
// prefix. A post with text but no files (a text or link post) gives no media.
func ParseRedditGalleryDL(output []byte) ([]RedditMediaItem, RedditText, error) {
	var messages []json.RawMessage
	if err := json.Unmarshal(output, &messages); err != nil {
		return nil, RedditText{}, fmt.Errorf("decode gallery-dl Reddit output: %w", err)
	}

	type post struct {
		Title    string `json:"title"`
		Selftext string `json:"selftext"`
		Message  string `json:"message"`
	}
	var items []RedditMediaItem
	var text RedditText
	var link string
	for _, raw := range messages {
		var message []json.RawMessage
		if err := json.Unmarshal(raw, &message); err != nil || len(message) < 2 {
			continue
		}
		var kind int
		if err := json.Unmarshal(message[0], &kind); err != nil {
			continue
		}
		switch kind {
		case -1: // an error
			var failure post
			_ = json.Unmarshal(message[1], &failure)
			return nil, RedditText{}, fmt.Errorf("gallery-dl: %s", failure.Message)
		case 2: // the post
			var data post
			if err := json.Unmarshal(message[1], &data); err == nil && text.IsEmpty() {
				text = redditPostText(redditYTDlpEntry{Title: data.Title, Description: data.Selftext})
			}
		case 3: // a file
			var mediaURL string
			if err := json.Unmarshal(message[1], &mediaURL); err != nil {
				continue
			}
			if videoURL, ok := strings.CutPrefix(mediaURL, "ytdl:"); ok {
				if isHTTPURL(videoURL) {
					items = append(items, RedditMediaItem{URL: videoURL, Type: helpers.MediaVideo})
				}
				continue
			}
			if !isHTTPURL(mediaURL) {
				continue
			}
			if mediaType := redditGalleryDLMediaType(mediaURL); mediaType != "" {
				items = append(items, RedditMediaItem{URL: mediaURL, Type: mediaType})
			}
		case 6: // a link post's link
			if link == "" {
				_ = json.Unmarshal(message[1], &link)
			}
		}
	}
	if len(items) == 0 && link != "" && isHTTPURL(link) {
		text.Body = strings.TrimSpace(text.Body + "\n\n" + link)
	}
	if len(items) == 0 && text.IsEmpty() {
		return nil, RedditText{}, fmt.Errorf("gallery-dl found nothing in the Reddit post")
	}
	return items, text, nil
}

// redditGalleryDLMediaType returns the type of a Reddit image link from
// gallery-dl, or "" for anything else. Animated gallery items are .gif or
// .mp4 links; Telegram plays both as GIFs.
func redditGalleryDLMediaType(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	switch strings.ToLower(filepath.Ext(parsed.Path)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return helpers.MediaImage
	case ".gif", ".mp4":
		return helpers.MediaGIF
	default:
		return ""
	}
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

func ParseRedditYTDlpMedia(output []byte) ([]RedditMediaItem, RedditText, error) {
	var data redditYTDlpEntry
	if err := json.Unmarshal(output, &data); err != nil {
		return nil, RedditText{}, fmt.Errorf("decode yt-dlp Reddit metadata: %w", err)
	}

	items := make([]RedditMediaItem, 0, len(data.Entries)+1)
	seen := make(map[string]bool)
	collectRedditYTDlpMedia(data, &items, seen)

	text := redditPostText(data)
	if len(items) == 0 {
		// A text post: yt-dlp found the post but nothing to download.
		if !text.IsEmpty() && data.URL == "" && len(data.Formats) == 0 && len(data.Entries) == 0 {
			return nil, text, nil
		}
		return nil, RedditText{}, fmt.Errorf("Reddit media URL not found")
	}
	return items, text, nil
}

// RedditText is a Reddit post's title and body, either of which may be empty.
// The body of a link post is the link.
type RedditText struct {
	Title string
	Body  string
}

// IsEmpty reports whether the post has neither a title nor a body.
func (t RedditText) IsEmpty() bool {
	return t.Title == "" && t.Body == ""
}

// String joins the title and body, separated by a blank line.
func (t RedditText) String() string {
	switch {
	case t.Body == "":
		return t.Title
	case t.Title == "":
		return t.Body
	default:
		return t.Title + "\n\n" + t.Body
	}
}

// redditPostText returns the post title and body, dropping a body that just
// repeats the title.
func redditPostText(entry redditYTDlpEntry) RedditText {
	text := RedditText{Title: strings.TrimSpace(entry.Title), Body: strings.TrimSpace(entry.Description)}
	if text.Body == text.Title {
		text.Body = ""
	}
	return text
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

// RedditVideo downloads the video of a Reddit post with yt-dlp, which first
// reads the post from Reddit. RedditPlaylistVideo avoids that request.
func RedditVideo(rawURL string) (string, func(), error) {
	if err := ValidateRedditURL(rawURL); err != nil {
		return "", func() {}, err
	}
	return downloadRedditVideo(rawURL)
}

// RedditPlaylistVideo downloads a Reddit video from its DASH or HLS playlist on
// v.redd.it, Reddit's video server, without asking Reddit for the post again.
func RedditPlaylistVideo(playlistURL string) (string, func(), error) {
	if !IsRedditVideoPlaylist(playlistURL) {
		return "", func() {}, fmt.Errorf("not a v.redd.it video playlist: %s", playlistURL)
	}
	return downloadRedditVideo(playlistURL)
}

// IsRedditVideoPlaylist reports whether rawURL is a video playlist on v.redd.it.
func IsRedditVideoPlaylist(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "v.redd.it") {
		return false
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".mpd", ".m3u8":
		return true
	}
	return false
}

func downloadRedditVideo(rawURL string) (string, func(), error) {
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
