package types

type PlaylistChannel struct {
	ChannelId   string
	ChannelName string
	CountryId   string
	LogoUrl     string
	Categories  []string
	// EventStart/EventEnd are the air window of a timed live event (unix
	// seconds), set only for ppv event channels; nil for everything else.
	EventStart *int64
	EventEnd   *int64
}
