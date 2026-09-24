package api

import (
	"cabrito/api/admin"
	"cabrito/api/aranha"
	"cabrito/api/live"
	live_stream "cabrito/api/live-stream"
	"cabrito/database"
	"net/http"
)

func Create(db *database.Persist) *http.ServeMux {
	mux := http.NewServeMux()

	apiAranha := aranha.Create(db)
	mux.HandleFunc("GET /api/aranha", apiAranha.Search)
	mux.HandleFunc("POST /api/aranha", apiAranha.Save)
	mux.HandleFunc("GET /api/aranha/1", apiAranha.A1status)
	mux.HandleFunc("POST /api/aranha/1", apiAranha.A1start)

	apiLive := live.Create(db)
	mux.HandleFunc("POST /api/live/iptv-org", apiLive.IptvOrg)
	mux.HandleFunc("GET /api/live/epg", apiLive.Epg)
	mux.HandleFunc("GET /api/live/epg/category", apiLive.EpgCategories)
	mux.HandleFunc("GET /api/live/playlist.m3u8", apiLive.Playlist)
	mux.HandleFunc("GET /api/live/xmltv.xml", apiLive.Xmltv)

	apiAdmin := admin.Create(db)
	mux.HandleFunc("GET /api/admin/channels", apiAdmin.ListChannels)
	mux.HandleFunc("POST /api/admin/channels", apiAdmin.CreateChannel)
	mux.HandleFunc("GET /api/admin/channels/{channelId}", apiAdmin.GetChannel)
	mux.HandleFunc("PUT /api/admin/channels/{channelId}", apiAdmin.UpdateChannel)
	mux.HandleFunc("DELETE /api/admin/channels/{channelId}", apiAdmin.DeleteChannel)
	mux.HandleFunc("GET /api/admin/sources", apiAdmin.ListSources)
	mux.HandleFunc("POST /api/admin/sources", apiAdmin.CreateSource)
	mux.HandleFunc("GET /api/admin/sources/{sourceId}", apiAdmin.GetSource)
	mux.HandleFunc("PUT /api/admin/sources/{sourceId}", apiAdmin.UpdateSource)
	mux.HandleFunc("DELETE /api/admin/sources/{sourceId}", apiAdmin.DeleteSource)
	mux.HandleFunc("GET /api/admin/logs", apiAdmin.StreamLogs)

	apiLiveStream := live_stream.Create(db)
	mux.HandleFunc("GET /api/live/stream/source", apiLiveStream.SearchSource)
	mux.HandleFunc("POST /api/live/stream/proxy", apiLiveStream.ProxyEncoder)
	mux.HandleFunc("POST /api/live/stream/import", apiLiveStream.ImportPlaylist)
	mux.HandleFunc("GET /api/live/stream/{channelId}/index.m3u8", apiLiveStream.Master)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/index.m3u8", apiLiveStream.Secondary)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/auth", apiLiveStream.Auth)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/{filename}", apiLiveStream.Segment)

	return mux
}
