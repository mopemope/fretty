package toneplan

import (
	"net/url"

	"github.com/mopemope/fretty.go/internal/config"
)

// SearchLink builds a TONE3000 search URL for the user to open. FretTTY never
// contacts the site. A query that is unsafe or names a device is left out.
func SearchLink(query string, audio config.Audio) string {
	v := url.Values{"format": {"nam"}, "gear": {"amp-cab"}}
	if query != "" && clean(query) == query && !mentionsDevice(query, audio) {
		v.Set("q", query)
	}
	return "https://www.tone3000.com/search?" + v.Encode()
}
