package types

type LiveStreamChannel struct {
	ChannelId      string `json:"channelId"`
	ChannelName    string `json:"channelName"`
	ChannelNameAlt string `json:"channelNameAlt,omitempty"`
	CountryId      string `json:"countryId,omitempty"`
	City           string `json:"city,omitempty"`
	Subdivision    string `json:"subdivision,omitempty"`
	Launched       string `json:"launched,omitempty"`
	Closed         string `json:"closed,omitempty"`
	ReplacedBy     string `json:"replacedBy,omitempty"`
	CustomName     string `json:"customName,omitempty"`
	LogoUrl        string `json:"logoUrl,omitempty"`
}
