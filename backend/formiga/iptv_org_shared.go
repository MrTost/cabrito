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
func splitStreamUrl(rawUrl string) (sourceUrl, sourceFile string, query url.Values, err error) {
	parsed, err := url.Parse(rawUrl)
	if err != nil {
		return "", "", nil, err
	}

	return parsed.Scheme + "://" + parsed.Host + path.Dir(parsed.Path) + "/", path.Base(parsed.Path), parsed.Query(), nil
}
