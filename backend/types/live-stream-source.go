package types

import (
	"net/http"
	"net/url"
	"time"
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
	// Blacklisted marks a source as excluded from the master playlist for new
	// playback sessions, regardless of health-tracker state. Persisted, so it
	// survives restarts until explicitly lifted in the UI.
	Blacklisted bool
	// BlacklistReason is who blacklisted it: "manual" (admin UI) or
	// "auto-unhealthy" (the cleanup task, after 7+ days down). "" when not
	// blacklisted.
	BlacklistReason string
	// DownSince is when the current outage streak started (persisted copy of
	// the health tracker's failure-streak start, so the clock survives
	// restarts). Zero when the source isn't in an outage.
	DownSince time.Time
	// LatencyMs is how long the last successful ingestion-time verify
	// request took to respond, in milliseconds — a cheap per-source signal
	// for ranking when a channel has more than one.
	LatencyMs  int
	ScanStatus string
}
