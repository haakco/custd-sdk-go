package custd

import (
	"net/http"
	"net/url"
	"time"
)

const singleAttemptTimeout = 2 * time.Second

// serverOrigin returns the scheme and host of a Custd server. It is false for anything more than an origin, and for
// plain HTTP to another machine.
func serverOrigin(baseURL string) (string, bool) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", false
	}
	host := parsed.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "host.docker.internal"
	secureOrLocal := parsed.Scheme == "https" || (parsed.Scheme == "http" && local)
	onlyOrigin := parsed.User == nil && parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == "" && (parsed.Path == "" || parsed.Path == "/")
	if parsed.Host == "" || !secureOrLocal || !onlyOrigin {
		return "", false
	}
	return parsed.Scheme + "://" + parsed.Host, true
}

// singleAttemptClient copies client, which may be nil, for one POST at a time: at most two seconds, no cookies and no
// redirects.
func singleAttemptClient(client *http.Client) *http.Client {
	bounded := http.Client{}
	if client != nil {
		bounded = *client
	}
	bounded.Jar = nil
	bounded.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	if bounded.Timeout <= 0 || bounded.Timeout > singleAttemptTimeout {
		bounded.Timeout = singleAttemptTimeout
	}
	return &bounded
}
