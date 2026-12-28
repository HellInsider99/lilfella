package visual

import (
	"fmt"
	"net/http"
	"net/url"

	"lilfella/helpers"
)

// maxShareRedirects limits the redirects followed for a share link. Some links
// take two: to the site's main address, then to the post.
const maxShareRedirects = 5

// shareClient returns each redirect instead of following it, so every hop can
// be checked before the next request. It keeps Go's default User-Agent:
// Instagram answers full browser ones with a page instead of a redirect.
var shareClient = &http.Client{
	Timeout:       helpers.HTTPTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// shareSite describes a site whose share links redirect to a post.
type shareSite struct {
	name       string
	isPostURL  func(string) bool
	isShareURL func(string) bool
}

// redirectTarget returns the absolute link a share link redirects to, given
// the redirect's Location header. It must be a post or share link of the same
// site, so a share link can't send the bot anywhere else.
func (site shareSite) redirectTarget(fromURL, location string) (string, error) {
	base, err := url.Parse(fromURL)
	if err != nil {
		return "", fmt.Errorf("parse %s share URL: %w", site.name, err)
	}
	target, err := base.Parse(location)
	if err != nil {
		return "", fmt.Errorf("parse %s share redirect: %w", site.name, err)
	}
	next := target.String()
	if !site.isPostURL(next) && !site.isShareURL(next) {
		return "", fmt.Errorf("%s share link redirected outside %s posts: %s", site.name, site.name, next)
	}
	return next, nil
}

// resolve follows a share link's redirects to the post link.
func (site shareSite) resolve(rawURL string) (string, error) {
	current := rawURL
	for range maxShareRedirects {
		response, err := shareClient.Get(current)
		if err != nil {
			return "", fmt.Errorf("open %s share link: %w", site.name, err)
		}
		response.Body.Close()
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" {
			return "", fmt.Errorf("%s share link answered %d without a redirect", site.name, response.StatusCode)
		}
		next, err := site.redirectTarget(current, location)
		if err != nil {
			return "", err
		}
		if site.isPostURL(next) {
			return next, nil
		}
		current = next
	}
	return "", fmt.Errorf("%s share link redirected more than %d times", site.name, maxShareRedirects)
}
