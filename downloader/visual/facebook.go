package visual

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// facebookPostPathPatterns are the paths of Facebook pages that show one post,
// video or reel. The scraper (scraper/src/extractors/facebook-parse.ts) checks
// the same list.
var facebookPostPathPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^/share/(?:[prv]/)?[A-Za-z0-9_-]+/?$`), // share links from the app
	regexp.MustCompile(`^/reel/\d+/?$`),
	regexp.MustCompile(`^/watch/?$`),                        // with ?v=<id>
	regexp.MustCompile(`^/(?:story|permalink|photo)\.php$`), // with ?story_fbid= or ?fbid=
	regexp.MustCompile(`^/photo/?$`),                        // with ?fbid=
	regexp.MustCompile(`^/[^/]+/posts/[^/]+/?$`),
	regexp.MustCompile(`^/[^/]+/videos/(?:[^/]+/)?\d+/?$`),
	regexp.MustCompile(`^/[^/]+/photos/.+$`),
	regexp.MustCompile(`^/groups/[^/]+/(?:posts|permalink)/\d+/?$`),
}

var fbWatchPathPattern = regexp.MustCompile(`^/[A-Za-z0-9_-]+/?$`)

// IsFacebookPostURL reports whether rawURL is a link to one Facebook post,
// video, reel or photo, including share links and fb.watch links. Profile and
// page links are not.
func IsFacebookPostURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "fb.watch":
		return fbWatchPathPattern.MatchString(parsed.Path)
	case "facebook.com", "www.facebook.com", "m.facebook.com", "web.facebook.com", "mbasic.facebook.com":
	default:
		return false
	}
	for _, pattern := range facebookPostPathPatterns {
		if pattern.MatchString(parsed.Path) {
			return true
		}
	}
	return false
}

// FacebookMedia reads a public Facebook post, video or reel through the
// scraper service and downloads its photos and videos. A text-only post gives
// no items and no error. The returned cleanup removes the downloaded files.
func FacebookMedia(rawURL string) (ScrapedMedia, func(), error) {
	if !IsFacebookPostURL(rawURL) {
		return ScrapedMedia{}, func() {}, fmt.Errorf("not a Facebook post link")
	}
	return scrapeAndDownload("facebook", rawURL)
}
