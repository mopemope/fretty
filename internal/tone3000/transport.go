package tone3000

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/netip"
	"strings"
)

const officialOrigin = "https://www.tone3000.com"

// A product integration requires the display and distribution terms, a
// registered client/redirect, an approved download origin, and independent
// file digests. No release configuration currently supplies these.
const officialIntegrationApproved = false

var ErrUnavailable = errors.New("TONE3000 integration is unavailable")

func localOrigin(origin string) bool {
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(origin, "http://"))
	return err == nil && origin == "http://"+addr.String() && addr.Addr().String() == "127.0.0.1" && addr.Port() != 0
}

func officialClient() (*http.Client, error) {
	if !officialIntegrationApproved {
		return nil, ErrUnavailable
	}
	// API requests only. Download URLs need their own approved rules.
	return boundClient(officialOrigin), nil
}

func mockClient(origin string) (*http.Client, error) {
	if !localOrigin(origin) {
		return nil, errOrigin
	}
	return boundClient(origin), nil
}

type originTransport struct {
	origin    string
	transport *http.Transport
}

func (t originTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u := req.URL
	if u.Scheme+"://"+u.Host != t.origin || u.User != nil || u.Opaque != "" || req.Host != u.Host {
		return nil, errOrigin
	}
	return t.transport.RoundTrip(req)
}

func boundClient(origin string) *http.Client {
	// Keep the scheme and authority fixed for every request. Deny even a
	// same-origin redirect, including a 307/308 token POST replay.
	return &http.Client{
		Transport: originTransport{origin, &http.Transport{
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 64 << 10,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
