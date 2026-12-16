package visual

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"lilfella/helpers"
)

// defaultScraperURL is where the scraper service (the scraper/ folder) listens
// when SCRAPER_URL is not set, as when both run on one machine without Docker.
const defaultScraperURL = "http://localhost:3000"

// scraperTimeout covers waiting in the scraper's queue and loading the post
// page in its browser.
const scraperTimeout = 60 * time.Second

// threadsDownloadTimeout limits downloading one photo or video.
const threadsDownloadTimeout = 3 * time.Minute

// threadsMaxFileBytes stops a download that is far larger than any Threads
// post file. Videos under it are shrunk to Telegram's limit afterwards.
const threadsMaxFileBytes = 1 << 30

// threadsMaxShareRedirects limits the redirects followed for a share link.
// threads.net/share/X takes two: to threads.com/share/X, then to the post.
const threadsMaxShareRedirects = 5

var (
	threadsPostPathPattern  = regexp.MustCompile(`^/@([A-Za-z0-9._]+)/post/([A-Za-z0-9_-]+)/?$`)
	threadsSharePathPattern = regexp.MustCompile(`^/share/[A-Za-z0-9_-]+/?$`)
)

var (
	scraperClient         = &http.Client{Timeout: scraperTimeout}
	threadsDownloadClient = &http.Client{Timeout: threadsDownloadTimeout}
	// threadsShareClient returns each redirect instead of following it, so
	// every hop can be checked before the next request.
	threadsShareClient = &http.Client{
		Timeout:       helpers.HTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

// ThreadsMediaItem is one photo or video of a Threads post, as a link.
type ThreadsMediaItem struct {
	URL  string
	Type string // helpers.MediaImage or helpers.MediaVideo
}

// ThreadsScrapedPost is a Threads post as the scraper service returns it.
type ThreadsScrapedPost struct {
	Author string
	Text   string
	Items  []ThreadsMediaItem
}

// ThreadsPost is a Threads post with its media downloaded, in post order.
type ThreadsPost struct {
	Items []helpers.MediaFile
	Text  string
}

// parseThreadsURL parses an http(s) link on threads.com or threads.net, or
// returns nil if rawURL is not one.
func parseThreadsURL(rawURL string) *url.URL {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Port() != "" {
		return nil
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "threads.com", "www.threads.com", "threads.net", "www.threads.net":
		return parsed
	default:
		return nil
	}
}

// ThreadsPostCode returns the code of a threads.com or threads.net post link,
// or "" if rawURL is not one.
func ThreadsPostCode(rawURL string) string {
	parsed := parseThreadsURL(rawURL)
	if parsed == nil {
		return ""
	}
	match := threadsPostPathPattern.FindStringSubmatch(parsed.Path)
	if match == nil {
		return ""
	}
	return match[2]
}

// IsThreadsShareURL reports whether rawURL is a Threads share link, such as
// https://www.threads.com/share/_2KN0xqW1, which redirects to a post.
func IsThreadsShareURL(rawURL string) bool {
	parsed := parseThreadsURL(rawURL)
	return parsed != nil && threadsSharePathPattern.MatchString(parsed.Path)
}

// ThreadsShareRedirectTarget returns the absolute link a share link redirects
// to, given the redirect's Location header. It must be a Threads post or share
// link, so a share link can't send the bot anywhere else.
func ThreadsShareRedirectTarget(fromURL, location string) (string, error) {
	base, err := url.Parse(fromURL)
	if err != nil {
		return "", fmt.Errorf("parse Threads share URL: %w", err)
	}
	target, err := base.Parse(location)
	if err != nil {
		return "", fmt.Errorf("parse Threads share redirect: %w", err)
	}
	next := target.String()
	if ThreadsPostCode(next) == "" && !IsThreadsShareURL(next) {
		return "", fmt.Errorf("Threads share link redirected outside Threads posts: %s", next)
	}
	return next, nil
}

// resolveThreadsShareURL follows a share link's redirects to the post link.
func resolveThreadsShareURL(rawURL string) (string, error) {
	current := rawURL
	for range threadsMaxShareRedirects {
		response, err := threadsShareClient.Get(current)
		if err != nil {
			return "", fmt.Errorf("open Threads share link: %w", err)
		}
		response.Body.Close()
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" {
			return "", fmt.Errorf("Threads share link answered %d without a redirect", response.StatusCode)
		}
		next, err := ThreadsShareRedirectTarget(current, location)
		if err != nil {
			return "", err
		}
		if ThreadsPostCode(next) != "" {
			return next, nil
		}
		current = next
	}
	return "", fmt.Errorf("Threads share link redirected more than %d times", threadsMaxShareRedirects)
}

// ThreadsMedia reads a Threads post through the scraper service and downloads
// its photos and videos. rawURL is a post link or a share link. A text-only
// post gives no items and no error. The returned cleanup removes the
// downloaded files.
func ThreadsMedia(rawURL string) (ThreadsPost, func(), error) {
	if IsThreadsShareURL(rawURL) {
		postURL, err := resolveThreadsShareURL(rawURL)
		if err != nil {
			return ThreadsPost{}, func() {}, err
		}
		rawURL = postURL
	}
	if ThreadsPostCode(rawURL) == "" {
		return ThreadsPost{}, func() {}, fmt.Errorf("Threads post code not found")
	}
	scraped, err := fetchThreadsPost(rawURL)
	if err != nil {
		return ThreadsPost{}, func() {}, err
	}
	if len(scraped.Items) == 0 {
		return ThreadsPost{Text: scraped.Text}, func() {}, nil
	}

	tempDir, err := os.MkdirTemp("", "lilfella-threads-")
	if err != nil {
		return ThreadsPost{}, func() {}, fmt.Errorf("create Threads temp directory: %w", err)
	}
	cleanups := []func(){func() { _ = os.RemoveAll(tempDir) }}
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	items := make([]helpers.MediaFile, 0, len(scraped.Items))
	for i, item := range scraped.Items {
		filePath, err := downloadThreadsItem(item, tempDir, fmt.Sprintf("%03d", i+1))
		if err != nil {
			cleanup()
			return ThreadsPost{}, func() {}, fmt.Errorf("Threads item %d: %w", i+1, err)
		}
		if item.Type == helpers.MediaVideo {
			fittedPath, fitCleanup, err := helpers.FitVideoToTelegramLimit(filePath)
			if err != nil {
				cleanup()
				return ThreadsPost{}, func() {}, err
			}
			cleanups = append(cleanups, fitCleanup)
			filePath = fittedPath
		}
		items = append(items, helpers.MediaFile{Path: filePath, Type: item.Type})
	}
	return ThreadsPost{Items: items, Text: scraped.Text}, cleanup, nil
}

func scraperBaseURL() string {
	if base := strings.TrimSpace(os.Getenv("SCRAPER_URL")); base != "" {
		return strings.TrimRight(base, "/")
	}
	return defaultScraperURL
}

func fetchThreadsPost(rawURL string) (ThreadsScrapedPost, error) {
	requestURL := scraperBaseURL() + "/threads?" + url.Values{"url": {rawURL}}.Encode()
	response, err := scraperClient.Get(requestURL)
	if err != nil {
		return ThreadsScrapedPost{}, fmt.Errorf("ask scraper for Threads post: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		return ThreadsScrapedPost{}, fmt.Errorf("read scraper response: %w", err)
	}
	return ParseThreadsScraperResponse(response.StatusCode, body)
}

// ParseThreadsScraperResponse reads the scraper's answer for a Threads post:
// the post on 200, or an error with the scraper's error code otherwise. Every
// media link must be an https link on Meta's CDN.
func ParseThreadsScraperResponse(status int, body []byte) (ThreadsScrapedPost, error) {
	if status != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &failure)
		if failure.Error == "" {
			failure.Error = "unknown"
		}
		return ThreadsScrapedPost{}, fmt.Errorf("scraper answered %d: %s", status, failure.Error)
	}

	var payload struct {
		Author string `json:"author"`
		Text   string `json:"text"`
		Items  []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ThreadsScrapedPost{}, fmt.Errorf("decode scraper response: %w", err)
	}

	post := ThreadsScrapedPost{Author: payload.Author, Text: strings.TrimSpace(payload.Text)}
	for _, item := range payload.Items {
		var mediaType string
		switch item.Type {
		case "photo":
			mediaType = helpers.MediaImage
		case "video":
			mediaType = helpers.MediaVideo
		default:
			return ThreadsScrapedPost{}, fmt.Errorf("unknown Threads media type %q", item.Type)
		}
		if !isThreadsMediaURL(item.URL) {
			return ThreadsScrapedPost{}, fmt.Errorf("unexpected Threads media URL: %s", item.URL)
		}
		post.Items = append(post.Items, ThreadsMediaItem{URL: item.URL, Type: mediaType})
	}
	return post, nil
}

// isThreadsMediaURL reports whether rawURL is an https link on the CDNs that
// serve Threads media, so the bot downloads nothing else.
func isThreadsMediaURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return strings.HasSuffix(host, ".cdninstagram.com") || strings.HasSuffix(host, ".fbcdn.net")
}

// downloadThreadsItem saves one photo or video into dir as name plus an
// extension. Photos that are not JPEG or PNG (Threads often serves WebP) are
// converted to JPEG, which every Telegram app shows as a photo.
func downloadThreadsItem(item ThreadsMediaItem, dir, name string) (string, error) {
	response, err := threadsDownloadClient.Get(item.URL)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: HTTP %d", response.StatusCode)
	}

	contentType := strings.ToLower(response.Header.Get("Content-Type"))
	extension := ".mp4"
	if item.Type == helpers.MediaImage {
		switch {
		case strings.HasPrefix(contentType, "image/jpeg"):
			extension = ".jpg"
		case strings.HasPrefix(contentType, "image/png"):
			extension = ".png"
		default:
			extension = ".img"
		}
	}

	filePath := filepath.Join(dir, name+extension)
	file, err := os.Create(filePath)
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(response.Body, threadsMaxFileBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return "", fmt.Errorf("download: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("save file: %w", closeErr)
	}
	if written > threadsMaxFileBytes {
		return "", fmt.Errorf("file larger than %d bytes", threadsMaxFileBytes)
	}

	if extension != ".img" {
		return filePath, nil
	}
	jpegPath := filepath.Join(dir, name+".jpg")
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", filePath, "-frames:v", "1", "-q:v", "2", jpegPath}
	if output, err := helpers.RunTool("ffmpeg", args...); err != nil {
		return "", fmt.Errorf("convert %s photo to JPEG: %w: %s", contentType, err, output)
	}
	_ = os.Remove(filePath)
	return jpegPath, nil
}
