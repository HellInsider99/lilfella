package visual

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lilfella/helpers"
)

// The scraper service (the scraper/ folder) reads posts that yt-dlp and
// gallery-dl can't, such as Threads and Facebook posts, in a headless browser.
// It answers GET /<extractor>?url=<link> with the post's text and media links;
// this file asks it and downloads the media.

// defaultScraperURL is where the scraper listens when SCRAPER_URL is not set,
// as when the bot and the scraper run on one machine without Docker.
const defaultScraperURL = "http://localhost:3000"

// scraperTimeout covers waiting in the scraper's queue and loading the post
// page in its browser.
const scraperTimeout = 60 * time.Second

// scrapedDownloadTimeout limits downloading one photo or video.
const scrapedDownloadTimeout = 3 * time.Minute

// scrapedMaxFileBytes stops a download that is far larger than any post file.
// Videos under it are shrunk to Telegram's limit afterwards.
const scrapedMaxFileBytes = 1 << 30

var (
	scraperClient         = &http.Client{Timeout: scraperTimeout}
	scrapedDownloadClient = &http.Client{Timeout: scrapedDownloadTimeout}
)

// ScrapedMediaItem is one photo or video of a post, as a link.
type ScrapedMediaItem struct {
	URL  string
	Type string // helpers.MediaImage or helpers.MediaVideo
}

// ScrapedPost is a post as the scraper service returns it.
type ScrapedPost struct {
	Author string
	Text   string
	Items  []ScrapedMediaItem
}

// ScrapedMedia is a post with its media downloaded, in post order.
type ScrapedMedia struct {
	Items []helpers.MediaFile
	Text  string
}

// scrapeAndDownload asks the scraper's extractor for the post at rawURL and
// downloads its photos and videos. A text-only post gives no items and no
// error. The returned cleanup removes the downloaded files.
func scrapeAndDownload(extractor, rawURL string) (ScrapedMedia, func(), error) {
	scraped, err := fetchScrapedPost(extractor, rawURL)
	if err != nil {
		return ScrapedMedia{}, func() {}, err
	}
	if len(scraped.Items) == 0 {
		return ScrapedMedia{Text: scraped.Text}, func() {}, nil
	}

	tempDir, err := os.MkdirTemp("", "lilfella-"+extractor+"-")
	if err != nil {
		return ScrapedMedia{}, func() {}, fmt.Errorf("create %s temp directory: %w", extractor, err)
	}
	cleanups := []func(){func() { _ = os.RemoveAll(tempDir) }}
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	items := make([]helpers.MediaFile, 0, len(scraped.Items))
	for i, item := range scraped.Items {
		filePath, err := downloadScrapedItem(item, tempDir, fmt.Sprintf("%03d", i+1))
		if err != nil {
			cleanup()
			return ScrapedMedia{}, func() {}, fmt.Errorf("%s item %d: %w", extractor, i+1, err)
		}
		if item.Type == helpers.MediaVideo {
			fittedPath, fitCleanup, err := helpers.FitVideoToTelegramLimit(filePath)
			if err != nil {
				cleanup()
				return ScrapedMedia{}, func() {}, err
			}
			cleanups = append(cleanups, fitCleanup)
			filePath = fittedPath
		}
		items = append(items, helpers.MediaFile{Path: filePath, Type: item.Type})
	}
	return ScrapedMedia{Items: items, Text: scraped.Text}, cleanup, nil
}

func scraperBaseURL() string {
	if base := strings.TrimSpace(os.Getenv("SCRAPER_URL")); base != "" {
		return strings.TrimRight(base, "/")
	}
	return defaultScraperURL
}

func fetchScrapedPost(extractor, rawURL string) (ScrapedPost, error) {
	requestURL := scraperBaseURL() + "/" + extractor + "?" + url.Values{"url": {rawURL}}.Encode()
	response, err := scraperClient.Get(requestURL)
	if err != nil {
		return ScrapedPost{}, fmt.Errorf("ask scraper for %s post: %w", extractor, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		return ScrapedPost{}, fmt.Errorf("read scraper response: %w", err)
	}
	return ParseScraperResponse(response.StatusCode, body)
}

// ParseScraperResponse reads the scraper's answer: the post on 200, or an
// error with the scraper's error code otherwise. Every media link must be an
// https link on Meta's CDNs.
func ParseScraperResponse(status int, body []byte) (ScrapedPost, error) {
	if status != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &failure)
		if failure.Error == "" {
			failure.Error = "unknown"
		}
		return ScrapedPost{}, fmt.Errorf("scraper answered %d: %s", status, failure.Error)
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
		return ScrapedPost{}, fmt.Errorf("decode scraper response: %w", err)
	}

	post := ScrapedPost{Author: payload.Author, Text: strings.TrimSpace(payload.Text)}
	for _, item := range payload.Items {
		var mediaType string
		switch item.Type {
		case "photo":
			mediaType = helpers.MediaImage
		case "video":
			mediaType = helpers.MediaVideo
		default:
			return ScrapedPost{}, fmt.Errorf("unknown scraped media type %q", item.Type)
		}
		if !isMetaCDNURL(item.URL) {
			return ScrapedPost{}, fmt.Errorf("unexpected scraped media URL: %s", item.URL)
		}
		post.Items = append(post.Items, ScrapedMediaItem{URL: item.URL, Type: mediaType})
	}
	return post, nil
}

// isMetaCDNURL reports whether rawURL is an https link on the CDNs that serve
// Threads and Facebook media, so the bot downloads nothing else.
func isMetaCDNURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return strings.HasSuffix(host, ".cdninstagram.com") || strings.HasSuffix(host, ".fbcdn.net")
}

// saveDownload writes body to a new file at filePath, up to scrapedMaxFileBytes.
func saveDownload(body io.Reader, filePath string) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(body, scrapedMaxFileBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("download: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("save file: %w", closeErr)
	}
	if written > scrapedMaxFileBytes {
		return fmt.Errorf("file larger than %d bytes", scrapedMaxFileBytes)
	}
	return nil
}

// downloadScrapedItem saves one photo or video into dir as name plus an
// extension. Photos that are not JPEG or PNG (Threads often serves WebP) are
// converted to JPEG, which every Telegram app shows as a photo.
func downloadScrapedItem(item ScrapedMediaItem, dir, name string) (string, error) {
	response, err := scrapedDownloadClient.Get(item.URL)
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
	if err := saveDownload(response.Body, filePath); err != nil {
		return "", err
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
