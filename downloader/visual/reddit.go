package visual

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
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
// post, the body is or ends with the link).
//
// It runs yt-dlp once and reads the post's JSON, which yt-dlp saves with
// --write-pages, for the title, text, images, galleries and video playlist.
// yt-dlp itself fails on galleries, but by then it has saved the post.
// gallery-dl is not used: Reddit blocks its requests outright.
func RedditMedia(rawURL string) ([]RedditMediaItem, RedditText, error) {
	if err := ValidateRedditURL(rawURL); err != nil {
		return nil, RedditText{}, err
	}
	cookiesArgs, cleanupCookies, err := helpers.YtDlpCookiesArgs()
	if err != nil {
		return nil, RedditText{}, fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()
	pagesDir, err := os.MkdirTemp("", "lilfella-reddit-pages-")
	if err != nil {
		return nil, RedditText{}, fmt.Errorf("create Reddit pages directory: %w", err)
	}
	defer os.RemoveAll(pagesDir)

	// --ignore-no-formats-error makes yt-dlp return a text post's title and body
	// instead of failing with "No media found". --write-pages saves every page
	// it downloads into its working directory, pagesDir.
	args := append([]string{"--dump-single-json", "--no-warnings", "--skip-download", "--ignore-no-formats-error", "--write-pages"}, cookiesArgs...)
	args = append(args, rawURL)
	output, runErr := helpers.RunToolInDir(pagesDir, "yt-dlp", args...)

	if items, text, ok := redditPostFromPages(pagesDir); ok {
		return items, text, nil
	}
	if runErr != nil {
		if media, ok := RedditImageFromUnsupportedURL(output); ok {
			return []RedditMediaItem{media}, RedditText{}, nil
		}
		if redditRateLimitPattern.Match(output) {
			return nil, RedditText{}, fmt.Errorf("%w: yt-dlp: %s", ErrRedditRateLimited, lastBytes(output, 300))
		}
		return nil, RedditText{}, fmt.Errorf("inspect Reddit media with yt-dlp: %w: %s", runErr, output)
	}
	log.Printf("Reddit post page not found in yt-dlp's saved pages; using its metadata")
	return ParseRedditYTDlpMedia(output)
}

// redditPostFromPages finds the post's JSON among the pages yt-dlp saved (its
// other pages are HTML) and reads it. ok is false if there is none.
func redditPostFromPages(dir string) ([]RedditMediaItem, RedditText, bool) {
	pages, _ := filepath.Glob(filepath.Join(dir, "*.dump"))
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			continue
		}
		items, text, err := ParseRedditPostJSON(data)
		if err == nil {
			return items, text, true
		}
	}
	return nil, RedditText{}, false
}

// lastBytes returns the end of data, at most limit bytes, for error messages.
func lastBytes(data []byte, limit int) string {
	if len(data) > limit {
		data = data[len(data)-limit:]
	}
	return strings.TrimSpace(string(data))
}

// redditPost holds the fields of a Reddit post (a "t3" thing) that the bot
// uses. Without raw_json=1, as yt-dlp asks, Reddit HTML-escapes its text and
// URLs ("&amp;"), so they are unescaped before use.
type redditPost struct {
	Title         string                         `json:"title"`
	Selftext      string                         `json:"selftext"`
	URL           string                         `json:"url"`
	IsSelf        bool                           `json:"is_self"`
	IsVideo       bool                           `json:"is_video"`
	GalleryData   *redditGalleryData             `json:"gallery_data"`
	MediaMetadata map[string]redditMediaMetadata `json:"media_metadata"`
	SecureMedia   *redditPostMedia               `json:"secure_media"`
	Media         *redditPostMedia               `json:"media"`
	// A crosspost's media is in the original post, the last one here.
	CrosspostParentList []redditPost `json:"crosspost_parent_list"`
}

type redditGalleryData struct {
	Items []struct {
		MediaID string `json:"media_id"`
	} `json:"items"`
}

type redditMediaMetadata struct {
	Status string `json:"status"`
	Kind   string `json:"e"` // "Image" or "AnimatedImage"
	Source struct {
		URL string `json:"u"`
		GIF string `json:"gif"`
		MP4 string `json:"mp4"`
	} `json:"s"`
}

type redditPostMedia struct {
	RedditVideo *struct {
		DashURL     string `json:"dash_url"`
		HLSURL      string `json:"hls_url"`
		FallbackURL string `json:"fallback_url"`
	} `json:"reddit_video"`
}

// ParseRedditPostJSON reads a post page from Reddit's JSON API (what
// reddit.com/comments/<id>/.json returns): the post's title and body, and its
// images, gallery items or video. A video's URL is its DASH or HLS playlist on
// v.redd.it, or "" if the page has none. A link post's link becomes its body.
func ParseRedditPostJSON(data []byte) ([]RedditMediaItem, RedditText, error) {
	var listings []struct {
		Data struct {
			Children []struct {
				Kind string     `json:"kind"`
				Data redditPost `json:"data"`
			} `json:"children"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &listings); err != nil {
		return nil, RedditText{}, fmt.Errorf("decode Reddit post page: %w", err)
	}
	if len(listings) == 0 || len(listings[0].Data.Children) == 0 || listings[0].Data.Children[0].Kind != "t3" {
		return nil, RedditText{}, fmt.Errorf("no Reddit post in page")
	}
	post := listings[0].Data.Children[0].Data

	text := redditPostText(redditYTDlpEntry{
		Title:       html.UnescapeString(post.Title),
		Description: html.UnescapeString(post.Selftext),
	})
	media := post
	if n := len(post.CrosspostParentList); n > 0 {
		media = post.CrosspostParentList[n-1]
	}
	items := redditPostItems(media)
	if len(items) == 0 && !media.IsSelf {
		if link := html.UnescapeString(media.URL); isHTTPURL(link) && !strings.Contains(link, "/comments/") {
			text.Body = strings.TrimSpace(text.Body + "\n\n" + link)
		}
	}
	if len(items) == 0 && text.IsEmpty() {
		return nil, RedditText{}, fmt.Errorf("Reddit post has no media or text")
	}
	return items, text, nil
}

func redditPostItems(post redditPost) []RedditMediaItem {
	if post.GalleryData != nil {
		var items []RedditMediaItem
		for _, galleryItem := range post.GalleryData.Items {
			meta, ok := post.MediaMetadata[galleryItem.MediaID]
			if !ok || meta.Status != "valid" {
				continue
			}
			switch {
			case meta.Kind == "AnimatedImage" && meta.Source.MP4 != "":
				items = append(items, RedditMediaItem{URL: html.UnescapeString(meta.Source.MP4), Type: helpers.MediaGIF})
			case meta.Kind == "AnimatedImage" && meta.Source.GIF != "":
				items = append(items, RedditMediaItem{URL: html.UnescapeString(meta.Source.GIF), Type: helpers.MediaGIF})
			case meta.Source.URL != "":
				items = append(items, RedditMediaItem{URL: redditFullImage(html.UnescapeString(meta.Source.URL)), Type: helpers.MediaImage})
			}
		}
		return items
	}

	if post.IsVideo {
		for _, media := range []*redditPostMedia{post.SecureMedia, post.Media} {
			if media == nil || media.RedditVideo == nil {
				continue
			}
			for _, playlist := range []string{media.RedditVideo.DashURL, media.RedditVideo.HLSURL} {
				if playlist = html.UnescapeString(playlist); IsRedditVideoPlaylist(playlist) {
					return []RedditMediaItem{{URL: playlist, Type: helpers.MediaVideo}}
				}
			}
		}
		// No playlist: RedditVideo downloads the video from the post instead.
		return []RedditMediaItem{{Type: helpers.MediaVideo}}
	}

	link := html.UnescapeString(post.URL)
	parsed, err := url.Parse(link)
	if err != nil {
		return nil
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "i.redd.it", "preview.redd.it":
	default:
		return nil
	}
	switch strings.ToLower(filepath.Ext(parsed.Path)) {
	case ".gif":
		return []RedditMediaItem{{URL: link, Type: helpers.MediaGIF}}
	case ".jpg", ".jpeg", ".png", ".webp":
		return []RedditMediaItem{{URL: redditFullImage(link), Type: helpers.MediaImage}}
	}
	return nil
}

// redditFullImage turns a preview.redd.it link, which is a resized copy, into
// the full image on i.redd.it.
func redditFullImage(imageURL string) string {
	parsed, err := url.Parse(imageURL)
	if err != nil || !strings.EqualFold(parsed.Hostname(), "preview.redd.it") {
		return imageURL
	}
	return "https://i.redd.it" + parsed.Path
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
