package types

import (
	"net/http"
	"net/url"
)

type LiveStreamSource struct {
	SourceId        string
	ChannelId       string
	CountryId       string
	LangId          string
	ProviderId      string
	ChannelName     string
	ChannelNum      string
	ChannelUrl      string
	ChannelCountry  string
	ChannelLang     string
	SourceUrl       string
	SourceFile      string
	SourceHeaders   http.Header
	SourceQuery     url.Values
	SourceStreamKey map[string]string
	Resolution      string
	// LatencyMs is how long the last successful ingestion-time verify
	// request took to respond, in milliseconds — a cheap per-source signal
	// for ranking when a channel has more than one.
	LatencyMs  int
	ScanStatus string
}
