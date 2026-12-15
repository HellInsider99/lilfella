package visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"lilfella/helpers"
)

type TwitterResponse struct {
	Text          string             `json:"text"`
	MediaURL      string             `json:"media_url"`
	MediaURLs     json.RawMessage    `json:"mediaURLs"`
	MediaExtended []TwitterMediaItem `json:"media_extended"`
}

type TwitterMediaItem struct {
	URL  string `json:"url"`
	Type string `json:"type"`
}

func parseTwitterMediaURLs(raw json.RawMessage) []TwitterMediaItem {
	if len(raw) == 0 {
		return nil
	}

	// Try array of objects: [{"url":"...", "type":"..."}]
	var mediaObjects []TwitterMediaItem
	if err := json.Unmarshal(raw, &mediaObjects); err == nil {
		media := make([]TwitterMediaItem, 0, len(mediaObjects))
		for _, item := range mediaObjects {
			if item.URL != "" {
				item.Type = twitterMediaType(item.Type, item.URL)
				media = append(media, item)
			}
		}
		return media
	}

	// Try array of strings: ["https://..."]
	var mediaStrings []string
	if err := json.Unmarshal(raw, &mediaStrings); err == nil {
		media := make([]TwitterMediaItem, 0, len(mediaStrings))
		for _, mediaURL := range mediaStrings {
			if mediaURL != "" {
				media = append(media, TwitterMediaItem{URL: mediaURL, Type: inferTwitterMediaType(mediaURL)})
			}
		}
		return media
	}

	// Try single string: "https://..."
	var single string
	if err := json.Unmarshal(raw, &single); err == nil && single != "" {
		return []TwitterMediaItem{{URL: single, Type: inferTwitterMediaType(single)}}
	}

	return nil
}

// TwitterMedia returns a tweet's media and its text ("" if none). A text-only
// tweet gives no media and no error.
func TwitterMedia(rawURL string) ([]TwitterMediaItem, string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", fmt.Errorf("parse Twitter URL: %w", err)
	}
	parsed.Scheme = "https"
	parsed.Host = "api.vxtwitter.com"

	response, err := helpers.HTTPClient.Get(parsed.String())
	if err != nil {
		return nil, "", fmt.Errorf("request Twitter proxy: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("Twitter proxy returned %s", response.Status)
	}

	var payload TwitterResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, "", fmt.Errorf("decode Twitter proxy response: %w", err)
	}
	media := ParseTwitterMedia(payload)
	text := CleanTweetText(payload.Text)
	if len(media) == 0 && text == "" {
		return nil, "", fmt.Errorf("tweet has no media or text")
	}
	return media, text, nil
}

var trailingTCoLinkPattern = regexp.MustCompile(`(?:\s*https://t\.co/[A-Za-z0-9]+)+\s*$`)

// CleanTweetText removes the t.co links at the end of a tweet's text. Twitter
// appends them for attached media, which the bot sends anyway.
func CleanTweetText(text string) string {
	return strings.TrimSpace(trailingTCoLinkPattern.ReplaceAllString(text, ""))
}

func ParseTwitterMedia(payload TwitterResponse) []TwitterMediaItem {
	if len(payload.MediaExtended) > 0 {
		media := make([]TwitterMediaItem, 0, len(payload.MediaExtended))
		for _, item := range payload.MediaExtended {
			if item.URL != "" {
				item.Type = twitterMediaType(item.Type, item.URL)
				media = append(media, item)
			}
		}
		if len(media) > 0 {
			return media
		}
	}

	media := parseTwitterMediaURLs(payload.MediaURLs)
	if len(media) == 0 && payload.MediaURL != "" {
		media = []TwitterMediaItem{{URL: payload.MediaURL, Type: inferTwitterMediaType(payload.MediaURL)}}
	}
	return media
}

// twitterMediaType returns the media type for a proxy item: the "type" the
// proxy gave, in this package's terms, or one inferred from the URL if it gave
// none. The proxy marks GIFs "gif"; Twitter's own name for them is "animated_gif".
func twitterMediaType(proxyType, rawURL string) string {
	switch proxyType {
	case "":
		return inferTwitterMediaType(rawURL)
	case "gif", "animated_gif":
		return helpers.MediaGIF
	default:
		return proxyType
	}
}

func inferTwitterMediaType(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	// Twitter stores GIFs as .mp4 files under /tweet_video/; real videos are elsewhere.
	if strings.EqualFold(parsed.Hostname(), "video.twimg.com") && strings.HasPrefix(parsed.Path, "/tweet_video/") {
		return helpers.MediaGIF
	}
	if strings.EqualFold(filepath.Ext(parsed.Path), ".mp4") || strings.EqualFold(parsed.Hostname(), "video.twimg.com") {
		return helpers.MediaVideo
	}
	if strings.EqualFold(parsed.Hostname(), "pbs.twimg.com") || strings.EqualFold(filepath.Ext(parsed.Path), ".jpg") ||
		strings.EqualFold(filepath.Ext(parsed.Path), ".jpeg") || strings.EqualFold(filepath.Ext(parsed.Path), ".png") {
		return helpers.MediaImage
	}
	return ""
}
