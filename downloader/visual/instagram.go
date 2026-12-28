package visual

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"lilfella/helpers"
)

var (
	instagramPostPathPattern  = regexp.MustCompile(`^/(?:reels?|p)/([A-Za-z0-9_-]+)/?$`)
	instagramSharePathPattern = regexp.MustCompile(`^/share/(?:(?:reels?|p)/)?[A-Za-z0-9_-]+/?$`)
)

var instagramShare = shareSite{
	name:       "Instagram",
	isPostURL:  func(rawURL string) bool { return InstagramShortcode(rawURL) != "" },
	isShareURL: IsInstagramShareURL,
}

// InstagramPost is the downloaded media of a post in post order, plus the
// post's caption (empty if it has none or it could not be read).
type InstagramPost struct {
	Items       []helpers.MediaFile
	Description string
	Music       *InstagramAudio // the music of a carousel, or nil
}

// InstagramAudio is the downloaded part of a track that plays over a carousel.
// Title and Artist are empty if unknown.
type InstagramAudio struct {
	Path   string
	Title  string
	Artist string
}

// InstagramMedia downloads every image and video of an Instagram post, reel or
// carousel using gallery-dl, along with the post caption. If gallery-dl fails,
// it falls back to yt-dlp, which can only fetch videos. rawURL is a post link or
// a share link.
func InstagramMedia(rawURL string) (InstagramPost, func(), error) {
	if IsInstagramShareURL(rawURL) {
		postURL, err := instagramShare.resolve(rawURL)
		if err != nil {
			return InstagramPost{}, func() {}, err
		}
		rawURL = postURL
	}
	if InstagramShortcode(rawURL) == "" {
		return InstagramPost{}, func() {}, fmt.Errorf("Instagram shortcode not found")
	}

	post, cleanup, galleryErr := instagramGalleryDLMedia(rawURL)
	if galleryErr == nil {
		return post, cleanup, nil
	}

	videoPath, description, videoCleanup, ytErr := instagramYtDlpVideo(rawURL)
	if ytErr != nil {
		return InstagramPost{}, func() {}, fmt.Errorf("gallery-dl: %v; yt-dlp fallback: %w", galleryErr, ytErr)
	}
	return InstagramPost{
		Items:       []helpers.MediaFile{{Path: videoPath, Type: helpers.MediaVideo}},
		Description: description,
	}, videoCleanup, nil
}

func instagramGalleryDLMedia(rawURL string) (InstagramPost, func(), error) {
	cookiesArgs, cleanupCookies, err := helpers.InstagramYtDlpCookiesArgs()
	if err != nil {
		return InstagramPost{}, func() {}, fmt.Errorf("configure gallery-dl cookies: %w", err)
	}
	defer cleanupCookies()

	// --write-metadata saves a "<file>.json" next to each file; it holds the caption.
	// --write-pages saves Instagram's API responses; they say which part of the
	// music the author selected, which gallery-dl's metadata leaves out.
	tempDir, cleanupDir, err := helpers.RunGalleryDL(rawURL, cookiesArgs, "--write-metadata", "--write-pages")
	if err != nil {
		return InstagramPost{}, func() {}, fmt.Errorf("Instagram post: %w", err)
	}
	cleanups := []func(){cleanupDir}
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	items, err := helpers.CollectMediaFiles(tempDir)
	if err != nil {
		cleanup()
		return InstagramPost{}, func() {}, err
	}
	description := helpers.ReadMetadataText(tempDir, "description")

	// A photo with music becomes a video, as Telegram photos have no sound. In a
	// carousel the music belongs to all the pictures, and an album can't play it,
	// so it is returned as a separate audio file.
	var carouselMusic *InstagramAudio
	if len(items) > 1 || items[0].Type == helpers.MediaImage {
		if music, ok := readInstagramMusic(tempDir, InstagramShortcode(rawURL)); ok {
			var musicErr error
			if len(items) > 1 {
				carouselMusic, musicErr = instagramMusicClip(music, tempDir)
			} else {
				var videoPath string
				if videoPath, musicErr = instagramPhotoWithMusic(items[0].Path, music, tempDir); musicErr == nil {
					items[0] = helpers.MediaFile{Path: videoPath, Type: helpers.MediaVideo}
				}
			}
			if musicErr != nil {
				log.Printf("Instagram photo music unavailable; sending the post without it: %v", musicErr)
			}
		}
	}

	for i, item := range items {
		if item.Type != helpers.MediaVideo {
			continue
		}
		fittedPath, compressionCleanup, err := helpers.FitVideoToTelegramLimit(item.Path)
		if err != nil {
			cleanup()
			return InstagramPost{}, func() {}, err
		}
		cleanups = append(cleanups, compressionCleanup)
		items[i].Path = fittedPath
	}
	return InstagramPost{Items: items, Description: description, Music: carouselMusic}, cleanup, nil
}

// instagramYtDlpVideo downloads an Instagram video with yt-dlp and returns its
// path and the post caption.
func instagramYtDlpVideo(rawURL string) (string, string, func(), error) {
	if InstagramShortcode(rawURL) == "" {
		return "", "", func() {}, fmt.Errorf("Instagram reel shortcode not found")
	}

	cookiesArgs, cleanupCookies, err := helpers.InstagramYtDlpCookiesArgs()
	if err != nil {
		return "", "", func() {}, fmt.Errorf("configure yt-dlp cookies: %w", err)
	}
	defer cleanupCookies()

	tempDir, err := os.MkdirTemp("", "lilfella-instagram-")
	if err != nil {
		return "", "", func() {}, fmt.Errorf("create Instagram temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	outputPattern := filepath.Join(tempDir, "%(id)s.%(ext)s")

	args := append([]string{"-f", "bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]", "-o", outputPattern}, helpers.FFmpegLocationArgs()...)
	args = append(args, "--merge-output-format", "mp4", "--write-info-json")
	args = append(args, cookiesArgs...)
	args = append(args, rawURL)
	if output, err := helpers.RunTool("yt-dlp", args...); err != nil {
		cleanup()
		return "", "", func() {}, fmt.Errorf("run yt-dlp for Instagram video: %w: %s", err, output)
	}

	description := helpers.ReadMetadataText(tempDir, "description")
	videoPath, err := helpers.FindFileWithExtension(tempDir, ".mp4")
	if err != nil {
		cleanup()
		return "", "", func() {}, err
	}
	videoPath, compressionCleanup, err := helpers.FitVideoToTelegramLimit(videoPath)
	if err != nil {
		cleanup()
		return "", "", func() {}, err
	}
	return videoPath, description, func() {
		compressionCleanup()
		cleanup()
	}, nil
}

// parseInstagramURL parses an http(s) link on instagram.com, or returns nil if
// rawURL is not one.
func parseInstagramURL(rawURL string) *url.URL {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Port() != "" {
		return nil
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "instagram.com", "www.instagram.com", "m.instagram.com":
		return parsed
	default:
		return nil
	}
}

// IsInstagramShareURL reports whether rawURL is an Instagram share link, such as
// https://www.instagram.com/share/ENBtTW3-v, which redirects to a post or reel.
func IsInstagramShareURL(rawURL string) bool {
	parsed := parseInstagramURL(rawURL)
	return parsed != nil && instagramSharePathPattern.MatchString(parsed.Path)
}

// InstagramShareRedirectTarget returns the absolute link a share link redirects
// to, given the redirect's Location header. It must be an Instagram post, reel
// or share link.
func InstagramShareRedirectTarget(fromURL, location string) (string, error) {
	return instagramShare.redirectTarget(fromURL, location)
}

// InstagramShortcode returns the shortcode of an Instagram post or reel link,
// or "" if rawURL is not one.
func InstagramShortcode(rawURL string) string {
	parsed := parseInstagramURL(rawURL)
	if parsed == nil {
		return ""
	}

	match := instagramPostPathPattern.FindStringSubmatch(parsed.Path)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}
