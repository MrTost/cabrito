package formiga

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var (
	idCaser    = cases.Title(language.English)
	idNonAlnum = regexp.MustCompile("[^a-zA-Z0-9]+")
)

// normalizeChannelId builds a channel id from a country and name the same
// way for every iptv-org-derived task (database and streams), by design:
// deriving the id from country+name rather than keeping whatever id the
// upstream source uses lets sources from different tasks — or different
// sources entirely, in the future — converge on the same catalog channel
// instead of creating a duplicate for the same real-world channel.
func normalizeChannelId(country, name string) string {
	return idNonAlnum.ReplaceAllString(strings.ReplaceAll(idCaser.String(country)+idCaser.String(name), " ", ""), "")
}

// splitStreamUrl breaks a direct stream URL into a base SourceUrl
// (scheme+host+dir), a SourceFile (the last path segment) and its query
// parameters — the shape live_stream_source expects so cabrito's proxy can
// reconstruct playback requests.
//
// A top-level stream URL ("https://host/file.m3u8") would otherwise yield the
// base "https://host//" (path.Dir gives "/" and the trailing separator is
// appended again); the proxy's relative-URI resolution then preserves that
// empty segment ("https://host//audio/...") and upstreams reject it (jmp2.uk
// answers 414). Clean.Join collapses the duplicate separator.
func splitStreamUrl(rawUrl string) (sourceUrl, sourceFile string, query url.Values, err error) {
	parsed, err := url.Parse(rawUrl)
	if err != nil {
		return "", "", nil, err
	}

	base := parsed.Scheme + "://" + parsed.Host + path.Dir(parsed.Path) + "/"
	// Collapse the doubled separator a top-level file produces
	// ("https://host//") so downstream relative-URI resolution doesn't
	// preserve an empty path segment that upstreams reject. Only the part
	// after "://" is touched — the scheme's own "//" must stay.
	if idx := strings.Index(base, "://"); idx >= 0 {
		base = base[:idx+3] + strings.ReplaceAll(base[idx+3:], "//", "/")
	}
	return base, path.Base(parsed.Path), parsed.Query(), nil
}
