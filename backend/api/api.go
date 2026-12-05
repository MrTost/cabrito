package api

import (
	"cabrito/api/admin"
	"cabrito/api/formiga"
	"cabrito/api/live"
	live_stream "cabrito/api/live-stream"
	"cabrito/database"
	"net/http"
)

// aranha (backend/api/aranha, backend/database/aranha) is disabled: its
// routes aren't registered below, so it no longer runs or is reachable. The
// code is left in place to move into formiga as a real task later.
//
// api/live's IptvOrg job is disabled the same way, replaced by formiga's
// iptv-org-database task (backend/formiga/iptv_org_database.go).

func Create(db *database.Persist) *http.ServeMux {
	mux := http.NewServeMux()

	apiLive := live.Create(db)
	mux.HandleFunc("GET /api/live/epg", apiLive.Epg)
	mux.HandleFunc("GET /api/live/epg/category", apiLive.EpgCategories)
	mux.HandleFunc("GET /api/live/playlist.m3u8", apiLive.Playlist)
	mux.HandleFunc("GET /api/live/xmltv.xml", apiLive.Xmltv)

	apiAdmin := admin.Create(db)
	mux.HandleFunc("GET /api/admin/channels", apiAdmin.ListChannels)
	mux.HandleFunc("GET /api/admin/countries", apiAdmin.ListCountries)
	mux.HandleFunc("GET /api/admin/categories", apiAdmin.ListCategories)
	mux.HandleFunc("POST /api/admin/channels", apiAdmin.CreateChannel)
	mux.HandleFunc("GET /api/admin/channels/{channelId}", apiAdmin.GetChannel)
	mux.HandleFunc("PUT /api/admin/channels/{channelId}", apiAdmin.UpdateChannel)
	mux.HandleFunc("DELETE /api/admin/channels/{channelId}", apiAdmin.DeleteChannel)
	mux.HandleFunc("GET /api/admin/devices", apiAdmin.ListDevices)
	mux.HandleFunc("POST /api/admin/devices", apiAdmin.CreateDevice)
	mux.HandleFunc("PUT /api/admin/devices/{deviceId}", apiAdmin.UpdateDevice)
	mux.HandleFunc("DELETE /api/admin/devices/{deviceId}", apiAdmin.DeleteDevice)
	mux.HandleFunc("POST /api/admin/channels/{channelId}/devices/{deviceId}", apiAdmin.AddChannelDevice)
	mux.HandleFunc("DELETE /api/admin/channels/{channelId}/devices/{deviceId}", apiAdmin.RemoveChannelDevice)
	mux.HandleFunc("GET /api/admin/sources", apiAdmin.ListSources)
	mux.HandleFunc("POST /api/admin/sources", apiAdmin.CreateSource)
	mux.HandleFunc("GET /api/admin/sources/{sourceId}", apiAdmin.GetSource)
	mux.HandleFunc("PUT /api/admin/sources/{sourceId}", apiAdmin.UpdateSource)
	mux.HandleFunc("PUT /api/admin/sources/{sourceId}/blacklist", apiAdmin.SetSourceBlacklisted)
	mux.HandleFunc("DELETE /api/admin/sources/{sourceId}", apiAdmin.DeleteSource)
	mux.HandleFunc("GET /api/admin/logs", apiAdmin.StreamLogs)

	apiFormiga := formiga.Create()
	mux.HandleFunc("GET /api/formiga/tasks", apiFormiga.ListTasks)
	mux.HandleFunc("POST /api/formiga/tasks/{taskId}/schedule", apiFormiga.UpdateSchedule)
	mux.HandleFunc("POST /api/formiga/tasks/{taskId}/trigger", apiFormiga.TriggerTask)
	mux.HandleFunc("POST /api/formiga/tasks/{taskId}/stop", apiFormiga.StopTask)
	mux.HandleFunc("GET /api/formiga/tasks/{taskId}/executions", apiFormiga.ListExecutions)
	mux.HandleFunc("GET /api/formiga/executions/{executionId}/logs", apiFormiga.StreamExecutionLog)
	mux.HandleFunc("GET /api/formiga/logs", apiFormiga.StreamLogs)

	// The proxy dials formiga's on-demand ppv resolver to re-resolve a stale
	// ppv source's m3u8 at play time; apiFormiga implements PpvResolver.
	apiLiveStream := live_stream.Create(db, apiFormiga)
	mux.HandleFunc("GET /api/live/stream/source", apiLiveStream.SearchSource)
	mux.HandleFunc("GET /api/live/stream/health", apiLiveStream.HealthStatuses)
	mux.HandleFunc("POST /api/live/stream/proxy", apiLiveStream.ProxyEncoder)
	mux.HandleFunc("POST /api/live/stream/import", apiLiveStream.ImportPlaylist)
	mux.HandleFunc("GET /api/live/stream/{channelId}/index.m3u8", apiLiveStream.Master)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/index.m3u8", apiLiveStream.Secondary)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/auth", apiLiveStream.Auth)
	mux.HandleFunc("GET /api/live/stream/{channelId}/{sourceId}/{filename}", apiLiveStream.Segment)

	return mux
}
