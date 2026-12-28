package visual

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	threadsPostPathPattern  = regexp.MustCompile(`^/@([A-Za-z0-9._]+)/post/([A-Za-z0-9_-]+)/?$`)
	threadsSharePathPattern = regexp.MustCompile(`^/share/[A-Za-z0-9_-]+/?$`)
)

var threadsShare = shareSite{
	name:       "Threads",
	isPostURL:  func(rawURL string) bool { return ThreadsPostCode(rawURL) != "" },
	isShareURL: IsThreadsShareURL,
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
	return threadsShare.redirectTarget(fromURL, location)
}

// ThreadsMedia reads a Threads post through the scraper service and downloads
// its photos and videos. rawURL is a post link or a share link. A text-only
// post gives no items and no error. The returned cleanup removes the
// downloaded files.
func ThreadsMedia(rawURL string) (ScrapedMedia, func(), error) {
	if IsThreadsShareURL(rawURL) {
		postURL, err := threadsShare.resolve(rawURL)
		if err != nil {
			return ScrapedMedia{}, func() {}, err
		}
		rawURL = postURL
	}
	if ThreadsPostCode(rawURL) == "" {
		return ScrapedMedia{}, func() {}, fmt.Errorf("Threads post code not found")
	}
	return scrapeAndDownload("threads", rawURL)
}
