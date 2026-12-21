package visual

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"lilfella/helpers"
)

// threadsMaxShareRedirects limits the redirects followed for a share link.
// threads.net/share/X takes two: to threads.com/share/X, then to the post.
const threadsMaxShareRedirects = 5

var (
	threadsPostPathPattern  = regexp.MustCompile(`^/@([A-Za-z0-9._]+)/post/([A-Za-z0-9_-]+)/?$`)
	threadsSharePathPattern = regexp.MustCompile(`^/share/[A-Za-z0-9_-]+/?$`)
)

var (
	// threadsShareClient returns each redirect instead of following it, so
	// every hop can be checked before the next request.
	threadsShareClient = &http.Client{
		Timeout:       helpers.HTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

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
func ThreadsMedia(rawURL string) (ScrapedMedia, func(), error) {
	if IsThreadsShareURL(rawURL) {
		postURL, err := resolveThreadsShareURL(rawURL)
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
