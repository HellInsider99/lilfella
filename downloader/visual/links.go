package visual

import (
	"regexp"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var (
	twitterURLPattern   = regexp.MustCompile(`https?://(?:www\.)?(?:x\.com|twitter\.com|vxtwitter\.com)/[^\s]+`)
	blueskyURLPattern   = regexp.MustCompile(`https?://(?:www\.)?bsky\.app/profile/[^/\s]+/post/[A-Za-z0-9]+`)
	threadsURLPattern   = regexp.MustCompile(`https?://(?:www\.)?threads\.(?:com|net)/(?:@[A-Za-z0-9._]+/post|share)/[A-Za-z0-9_-]+[^\s]*`)
	instagramURLPattern = regexp.MustCompile(`https?://(?:(?:www|m)\.)?instagram\.com/(?:reels?|p|share)/[^\s]+`)
	redditURLPattern    = regexp.MustCompile(`https?://(?:(?:www|old|new)\.)?reddit\.com/(?:r/[^/\s]+/(?:comments|s|gallery)/[^\s]+)[^\s]*|https?://redd\.it/[A-Za-z0-9]+[^\s]*`)
	shortsURLPattern    = regexp.MustCompile(`https?://(?:www\.)?(?:youtube\.com/shorts|music\.youtube\.com/shorts)/[^\s?]+`)
	// facebookURLPattern finds Facebook links of any kind; IsFacebookPostURL
	// then keeps only links to one post, video or reel.
	facebookURLPattern = regexp.MustCompile(`https?://(?:(?:www|m|web|mbasic)\.)?facebook\.com/[^\s]+|https?://fb\.watch/[^\s]+`)
	tiktokURLPattern   = regexp.MustCompile(`https?://(?:(?:www|m)\.)?tiktok\.com/(?:@[^/\s]+/(?:video|photo)/\d+|t/[^/\s]+)[^\s]*|https?://(?:vm|vt)\.tiktok\.com/[^\s]+`)
)

// Link types returned by FindDownloadableMedia.
const (
	LinkTwitter       = "twitter"
	LinkBluesky       = "bluesky"
	LinkInstagram     = "instagram"
	LinkThreads       = "threads"
	LinkFacebook      = "facebook"
	LinkReddit        = "reddit"
	LinkYouTubeShorts = "youtube-video"
	LinkTikTok        = "tiktok"
)

// FindDownloadableMedia returns the first supported media link in text and its
// link type, one of the Link constants.
func FindDownloadableMedia(text string) (string, string, bool) {
	if match := twitterURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkTwitter, true
	}
	if match := blueskyURLPattern.FindString(text); match != "" {
		return match, LinkBluesky, true
	}
	if match := instagramURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkInstagram, true
	}
	if match := threadsURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkThreads, true
	}
	for _, match := range facebookURLPattern.FindAllString(text, -1) {
		if match = strings.TrimRight(match, ".,!?)]}"); IsFacebookPostURL(match) {
			return match, LinkFacebook, true
		}
	}
	if match := redditURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkReddit, true
	}
	if match := shortsURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkYouTubeShorts, true
	}
	if match := tiktokURLPattern.FindString(text); match != "" {
		return strings.TrimRight(match, ".,!?)]}"), LinkTikTok, true
	}
	return "", "", false
}

// FindDownloadableMediaInMessage looks for a supported media link in the
// message text or caption, then in its hidden text links.
func FindDownloadableMediaInMessage(message *tgbotapi.Message) (string, string, bool) {
	if message == nil {
		return "", "", false
	}

	for _, text := range []string{message.Text, message.Caption} {
		if mediaURL, mediaType, ok := FindDownloadableMedia(text); ok {
			return mediaURL, mediaType, true
		}
	}

	for _, entities := range [][]tgbotapi.MessageEntity{message.Entities, message.CaptionEntities} {
		for _, entity := range entities {
			if entity.Type != "text_link" || entity.URL == "" {
				continue
			}
			if mediaURL, mediaType, ok := FindDownloadableMedia(entity.URL); ok {
				return mediaURL, mediaType, true
			}
		}
	}

	return "", "", false
}
