package live

import (
	"encoding/xml"
	"net/http"
	"time"
)

type xmltvIcon struct {
	Src string `xml:"src,attr"`
}

type xmltvChannel struct {
	Id          string     `xml:"id,attr"`
	DisplayName []string   `xml:"display-name"`
	Icon        *xmltvIcon `xml:"icon,omitempty"`
}

type xmltvDoc struct {
	XMLName    xml.Name         `xml:"tv"`
	Channels   []xmltvChannel   `xml:"channel"`
	Programmes []xmltvProgramme `xml:"programme"`
}

// xmltvProgramme is one airing. Only timed live events (ppv) carry a window;
// 24/7 channels and catalog channels get no programme at all.
type xmltvProgramme struct {
	Channel string   `xml:"channel,attr"`
	Start   string   `xml:"start,attr"`
	Stop    string   `xml:"stop,attr"`
	Title   []string `xml:"title"`
}

// xmltvTime formats a unix timestamp the way XMLTV guides carry it:
// "YYYYMMDDHHMMSS +0000" (UTC).
func xmltvTime(unix int64) string {
	return time.Unix(unix, 0).UTC().Format("20060102150405 -0700")
}

func (api *Api) Xmltv(w http.ResponseWriter, r *http.Request) {
	deviceId := r.URL.Query().Get("device")

	channels, err := api.db.LiveStreamChannel.SearchForPlaylist(deviceId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	base := requestBaseUrl(r)

	doc := xmltvDoc{}

	for _, channel := range channels {
		xmltvCh := xmltvChannel{
			Id:          channel.ChannelId,
			DisplayName: []string{channel.ChannelName},
		}

		if logoUrl := resolveLogoUrl(base, channel); logoUrl != "" {
			xmltvCh.Icon = &xmltvIcon{Src: logoUrl}
		}

		doc.Channels = append(doc.Channels, xmltvCh)

		// A timed live event (ppv) carries its air window on the channel row;
		// emit it as a <programme> so the client (UHF) can show when the event
		// starts and ends.
		if channel.EventStart != nil && channel.EventEnd != nil {
			doc.Programmes = append(doc.Programmes, xmltvProgramme{
				Channel: channel.ChannelId,
				Start:   xmltvTime(*channel.EventStart),
				Stop:    xmltvTime(*channel.EventEnd),
				Title:   []string{channel.ChannelName},
			})
		}
	}

	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=UTF-8")
	w.Write([]byte(xml.Header))
	w.Write(out)
}
