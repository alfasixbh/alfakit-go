package alfakit

import (
	"net/url"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// SafeRedirect is PHP's `Url::safeRedirect()`: url when the browser may be sent there after
// an action, "" otherwise (as if no URL had been set). Allowed are a path on this site (`/`
// then anything but a second `/`: `/admin/posts?page=2#x`) and an absolute http(s) URL
// without user info on the request's host (compared without port or scheme). With external,
// an absolute http(s) URL on any host is allowed too (a payment page). Never allowed:
// control characters or a backslash anywhere, protocol-relative (`//host`) or slash-less
// relative URLs (`posts/1`, `?page=2`), other schemes (`javascript:`, `mailto:`), user info.
// Without a request (r nil) no host is the request's host.
func SafeRedirect(location string, external bool, r *web.Request) string {
	location = strings.Trim(location, " \t\n\r\x00\x0b")
	if location == "" {
		return ""
	}
	for _, c := range []byte(location) {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return ""
		}
	}
	if location[0] == '/' {
		if len(location) > 1 && location[1] == '/' {
			return ""
		}
		return location
	}
	u, err := url.Parse(location)
	if err != nil || u.Opaque != "" || u.User != nil || u.Host == "" || u.Hostname() == "" {
		return ""
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return ""
	}
	if external || (r != nil && strings.EqualFold(u.Hostname(), r.Hostname())) {
		return location
	}
	return ""
}

// IsExternalRedirect is PHP's `Url::isExternalRedirect()`: whether an allowed redirect
// leaves the request's origin (an absolute URL with another scheme, host or port; the
// default port is the scheme's). Relative paths never leave it.
func IsExternalRedirect(location string, r *web.Request) bool {
	u, err := url.Parse(location)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := "http"
	if r != nil && r.IsSecure() {
		scheme = "https"
	}
	host := ""
	if r != nil {
		host = r.Host
	}
	here, err := url.Parse(scheme + "://" + host)
	if err != nil {
		return true
	}
	return !strings.EqualFold(u.Scheme, here.Scheme) || !strings.EqualFold(u.Hostname(), here.Hostname()) ||
		portOf(u) != portOf(here)
}

func portOf(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// followRedirect sends the browser to an allowed redirect: an Inertia visit leaving the
// origin gets a 409 with `X-Inertia-Location` (a full page load; an XHR visit would be
// blocked by CORS), anything else a 302.
func followRedirect(r *web.Request, location string) *web.Response {
	if IsExternalRedirect(location, r) {
		return inertia.Location(location)
	}
	return web.Redirect(location)
}
