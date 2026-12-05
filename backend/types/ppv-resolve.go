package types

// PpvResolveRequest and PpvResolveResponse are the two halves of the
// on-demand ppv resolution the proxy does when a viewer starts a ppv stream:
// the proxy asks formiga (which owns the headless-browser helper) for a fresh,
// signed m3u8 for a ppv event, instead of playing the stored one — whose
// indianservers.st token is time-boxed and can go stale between the 3h ingests.

// PpvResolveRequest identifies a ppv event to resolve: its uri_name (e.g.
// "nfl-network" or "nfl/2026-11-15/pit-cin") and the embed host to drive
// (the host the embed page is served from).
type PpvResolveRequest struct {
	UriName   string `json:"uriName"`
	EmbedHost string `json:"embedHost"`
}

// PpvResolveResponse is a freshly resolved, playable m3u8 plus the exact headers
// the indianservers host needs (Origin/Referer/UA, possibly a token) — the
// proxy replays them when it fetches the playlist. Headers are single-valued,
// which is true for every ppv header, so a flat map suffices.
type PpvResolveResponse struct {
	M3U8    string            `json:"m3u8"`
	Headers map[string]string `json:"headers"`
	Host    string            `json:"host"`
	Tag     string            `json:"tag"`
}
