package types

// LiveStreamSourceDto is the JSON representation of a live stream source used
// by the admin CRUD API. It intentionally omits the raw http.Header/url.Values
// fields, which are managed by the scan/import pipeline.
type LiveStreamSourceDto struct {
	SourceId       string `json:"sourceId"`
	ChannelId      string `json:"channelId,omitempty"`
	CountryId      string `json:"countryId,omitempty"`
	LangId         string `json:"langId,omitempty"`
	ProviderId     string `json:"providerId"`
	ChannelName    string `json:"channelName,omitempty"`
	ChannelNum     string `json:"channelNum,omitempty"`
	ChannelUrl     string `json:"channelUrl"`
	ChannelCountry string `json:"channelCountry,omitempty"`
	ChannelLang    string `json:"channelLang,omitempty"`
	SourceUrl      string `json:"sourceUrl,omitempty"`
	SourceFile     string `json:"sourceFile,omitempty"`
	Resolution     string `json:"resolution,omitempty"`
	ScanStatus     string `json:"scanStatus,omitempty"`
}
