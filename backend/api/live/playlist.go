package live

import (
	"cabrito/types"
	"fmt"
	"net/http"
	"os"
	"strings"
)

func (api *Api) Playlist(w http.ResponseWriter, r *http.Request) {
	deviceId := r.URL.Query().Get("device")

	channels, err := api.db.LiveStreamChannel.SearchForPlaylist(deviceId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	base := requestBaseUrl(r)

	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")

	for _, channel := range channels {
		groupTitle := "Uncategorized"
		if len(channel.Categories) > 0 {
			groupTitle = strings.Join(channel.Categories, " | ")
		}

		attrs := fmt.Sprintf(
			`tvg-id="%s" tvg-name="%s" group-title="%s"`,
			m3uAttr(channel.ChannelId),
			m3uAttr(channel.ChannelName),
			m3uAttr(groupTitle),
		)

		if logoUrl := resolveLogoUrl(base, channel); logoUrl != "" {
			attrs += fmt.Sprintf(` tvg-logo="%s"`, m3uAttr(logoUrl))
		}

		sb.WriteString(fmt.Sprintf("#EXTINF:-1 %s,%s\n", attrs, strings.ReplaceAll(channel.ChannelName, "\n", " ")))
		sb.WriteString(fmt.Sprintf("%s/api/live/stream/%s/index.m3u8\n", base, channel.ChannelId))
	}

	w.Header().Set("Content-Type", "audio/x-mpegurl")
	w.Write([]byte(sb.String()))
}

func requestBaseUrl(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, r.Host)
}

// resolveLogoUrl prefers an externally-supplied logo (e.g. from an imported
// playlist's tvg-logo) over the locally cached iptv-org logo PNG.
func resolveLogoUrl(base string, channel types.PlaylistChannel) string {
	if channel.LogoUrl != "" {
		return channel.LogoUrl
	}
	return cachedLogoUrl(base, channel.CountryId, channel.ChannelId)
}

func cachedLogoUrl(base, countryId, channelId string) string {
	logoPath := fmt.Sprintf("data/live/channel-logo/%s/%s.png", countryId, channelId)
	if _, err := os.Stat(logoPath); err != nil {
		return ""
	}
	return fmt.Sprintf("%s/data/live/channel-logo/%s/%s.png", base, countryId, channelId)
}

func m3uAttr(value string) string {
	value = strings.ReplaceAll(value, `"`, "'")
	value = strings.ReplaceAll(value, ",", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}
