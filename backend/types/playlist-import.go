package types

import "net/http"

type ImportedChannel struct {
	TvgId       string
	TvgName     string
	TvgLogo     string
	GroupTitle  string
	DisplayName string
	StreamUrl   string
	Headers     http.Header
}

type ImportPlaylistRequest struct {
	ProviderId  string      `json:"providerId"`
	PlaylistUrl string      `json:"playlistUrl"`
	Headers     http.Header `json:"headers"`
}

type ImportPlaylistResult struct {
	ChannelsFound   int `json:"channelsFound"`
	ChannelsLinked  int `json:"channelsLinked"`
	ChannelsCreated int `json:"channelsCreated"`
	SourcesRemoved  int `json:"sourcesRemoved"`
}
