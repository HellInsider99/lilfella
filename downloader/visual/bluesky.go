package visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"lilfella/helpers"
)

// blueskyAPI is Bluesky's public AppView. Its read endpoints need no account,
// but they skip posts whose authors hide them from logged-out visitors.
const blueskyAPI = "https://public.api.bsky.app/xrpc/"

var blueskyPostPathPattern = regexp.MustCompile(`^/profile/([^/]+)/post/([A-Za-z0-9]+)/?$`)

// BlueskyMediaItem is one image, video or GIF of a Bluesky post. For a video,
// URL is its HLS playlist, which DownloadBlueskyVideo turns into an mp4 file.
type BlueskyMediaItem struct {
	URL  string
	Type string
}

// BlueskyMedia returns the media of a Bluesky post and its text. A text-only
// post gives no media and no error.
func BlueskyMedia(rawURL string) ([]BlueskyMediaItem, string, error) {
	actor, rkey, err := ParseBlueskyPostURL(rawURL)
	if err != nil {
		return nil, "", err
	}
	did := actor
	if !strings.HasPrefix(actor, "did:") {
		did, err = resolveBlueskyHandle(actor)
		if err != nil {
			return nil, "", err
		}
	}

	postURI := fmt.Sprintf("at://%s/app.bsky.feed.post/%s", did, rkey)
	body, err := blueskyGet("app.bsky.feed.getPosts", url.Values{"uris": {postURI}})
	if err != nil {
		return nil, "", err
	}
	return ParseBlueskyPosts(body)
}

// ParseBlueskyPostURL returns the handle or DID and the record key of a
// bsky.app post link.
func ParseBlueskyPostURL(rawURL string) (string, string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", "", fmt.Errorf("parse Bluesky URL: %w", err)
	}
	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	if host != "bsky.app" {
		return "", "", fmt.Errorf("not a Bluesky URL: %s", rawURL)
	}
	match := blueskyPostPathPattern.FindStringSubmatch(parsed.EscapedPath())
	if match == nil {
		return "", "", fmt.Errorf("Bluesky post path not found in %s", rawURL)
	}
	actor, err := url.PathUnescape(match[1])
	if err != nil {
		return "", "", fmt.Errorf("decode Bluesky handle: %w", err)
	}
	return actor, match[2], nil
}

func resolveBlueskyHandle(handle string) (string, error) {
	body, err := blueskyGet("com.atproto.identity.resolveHandle", url.Values{"handle": {handle}})
	if err != nil {
		return "", err
	}
	var payload struct {
		DID string `json:"did"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("decode Bluesky handle response: %w", err)
	}
	if payload.DID == "" {
		return "", fmt.Errorf("Bluesky handle %q did not resolve", handle)
	}
	return payload.DID, nil
}

func blueskyGet(method string, query url.Values) ([]byte, error) {
	response, err := helpers.HTTPClient.Get(blueskyAPI + method + "?" + query.Encode())
	if err != nil {
		return nil, fmt.Errorf("request Bluesky %s: %w", method, err)
	}
	defer response.Body.Close()
	var body json.RawMessage
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode Bluesky %s response (%s): %w", method, response.Status, err)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Bluesky %s returned %s: %s", method, response.Status, body)
	}
	return body, nil
}

type blueskyPostsResponse struct {
	Posts []struct {
		Record struct {
			Text string `json:"text"`
		} `json:"record"`
		Embed *blueskyEmbed `json:"embed"`
	} `json:"posts"`
}

// blueskyEmbed covers the embed views of app.bsky.feed.defs#postView that
// carry media. Fields of other embed types are left empty.
type blueskyEmbed struct {
	Type string `json:"$type"`
	// app.bsky.embed.images#view
	Images []blueskyImage `json:"images"`
	// app.bsky.embed.gallery#view
	Items []blueskyImage `json:"items"`
	// app.bsky.embed.video#view
	Playlist string `json:"playlist"`
	// app.bsky.embed.external#view
	External *struct {
		URI string `json:"uri"`
	} `json:"external"`
	// app.bsky.embed.recordWithMedia#view: the quoting post's own media
	Media *blueskyEmbed `json:"media"`
}

type blueskyImage struct {
	Fullsize string `json:"fullsize"`
}

// ParseBlueskyPosts reads the post's media and text from an
// app.bsky.feed.getPosts response for one post. An empty response means the
// post was deleted or its author hides it from logged-out visitors.
func ParseBlueskyPosts(body []byte) ([]BlueskyMediaItem, string, error) {
	var payload blueskyPostsResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "", fmt.Errorf("decode Bluesky post: %w", err)
	}
	if len(payload.Posts) == 0 {
		return nil, "", fmt.Errorf("Bluesky post not found or hidden from logged-out users")
	}
	post := payload.Posts[0]
	return blueskyEmbedMedia(post.Embed), strings.TrimSpace(post.Record.Text), nil
}

func blueskyEmbedMedia(embed *blueskyEmbed) []BlueskyMediaItem {
	if embed == nil {
		return nil
	}
	switch embed.Type {
	case "app.bsky.embed.images#view":
		return blueskyImages(embed.Images)
	case "app.bsky.embed.gallery#view":
		// Gallery items are images today; any other kind has no fullsize and is skipped.
		return blueskyImages(embed.Items)
	case "app.bsky.embed.video#view":
		if embed.Playlist == "" {
			return nil
		}
		return []BlueskyMediaItem{{URL: embed.Playlist, Type: helpers.MediaVideo}}
	case "app.bsky.embed.external#view":
		// A link card. GIFs picked in the Bluesky app are Tenor links ending in .gif.
		if embed.External != nil && isBlueskyGIFLink(embed.External.URI) {
			return []BlueskyMediaItem{{URL: embed.External.URI, Type: helpers.MediaGIF}}
		}
		return nil
	case "app.bsky.embed.recordWithMedia#view":
		return blueskyEmbedMedia(embed.Media)
	default:
		return nil
	}
}

func blueskyImages(images []blueskyImage) []BlueskyMediaItem {
	media := make([]BlueskyMediaItem, 0, len(images))
	for _, image := range images {
		if image.Fullsize != "" {
			media = append(media, BlueskyMediaItem{URL: blueskyJPEG(image.Fullsize), Type: helpers.MediaImage})
		}
	}
	return media
}

// blueskyJPEG asks Bluesky's image CDN for a JPEG. It serves WebP by default,
// which Telegram does not reliably accept for photos sent by URL.
func blueskyJPEG(imageURL string) string {
	parsed, err := url.Parse(imageURL)
	if err != nil || !strings.EqualFold(parsed.Hostname(), "cdn.bsky.app") || strings.Contains(parsed.Path, "@") {
		return imageURL
	}
	parsed.Path += "@jpeg"
	return parsed.String()
}

func isBlueskyGIFLink(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return false
	}
	return strings.EqualFold(path.Ext(parsed.Path), ".gif")
}

// DownloadBlueskyVideo saves a Bluesky video from its HLS playlist as an mp4
// that fits Telegram's upload limit. Telegram cannot play an HLS link itself.
func DownloadBlueskyVideo(playlistURL string) (string, func(), error) {
	parsed, err := url.Parse(playlistURL)
	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "video.bsky.app") {
		return "", func() {}, fmt.Errorf("unexpected Bluesky video playlist URL: %s", playlistURL)
	}

	tempDir, err := os.MkdirTemp("", "lilfella-bluesky-")
	if err != nil {
		return "", func() {}, fmt.Errorf("create Bluesky temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	videoPath := filepath.Join(tempDir, "video.mp4")

	// Without -map, ffmpeg takes the best video and audio variants of the playlist.
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "https,tls,tcp,crypto,hls",
		"-i", playlistURL, "-c", "copy", "-movflags", "+faststart", videoPath}
	if output, err := helpers.RunTool("ffmpeg", args...); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("download Bluesky video with ffmpeg: %w: %s", err, output)
	}

	fittedPath, compressionCleanup, err := helpers.FitVideoToTelegramLimit(videoPath)
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	return fittedPath, func() {
		compressionCleanup()
		cleanup()
	}, nil
}
