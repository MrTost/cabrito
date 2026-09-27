package live

import (
	"encoding/xml"
	"net/http"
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
	XMLName  xml.Name       `xml:"tv"`
	Channels []xmltvChannel `xml:"channel"`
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
