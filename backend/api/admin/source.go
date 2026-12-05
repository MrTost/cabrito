package admin

import (
	"cabrito/types"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ListSources handles
// GET /api/admin/sources?search=&channelId=&unassigned=&page=&pageSize=
func (api *AdminApi) ListSources(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	search := query.Get("search")
	channelId := query.Get("channelId")
	unassigned := query.Get("unassigned") == "true"
	blacklistedOnly := query.Get("blacklisted") == "true"

	page, err := positiveIntParam(query, "page", 1)
	if err != nil {
		http.Error(w, "page must be a positive integer", http.StatusBadRequest)
		return
	}

	pageSize, err := positiveIntParam(query, "pageSize", defaultPageSize)
	if err != nil {
		http.Error(w, "pageSize must be a positive integer", http.StatusBadRequest)
		return
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	sources, total, err := api.db.LiveStreamSource.List(search, channelId, unassigned, blacklistedOnly, pageSize, (page-1)*pageSize)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if sources == nil {
		sources = []types.LiveStreamSourceDto{}
	}

	writeJson(w, sourceListResult{Items: sources, Total: total, Page: page, PageSize: pageSize})
}

type sourceListResult struct {
	Items    []types.LiveStreamSourceDto `json:"items"`
	Total    int                         `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"pageSize"`
}

// GetSource handles GET /api/admin/sources/{sourceId}
func (api *AdminApi) GetSource(w http.ResponseWriter, r *http.Request) {
	sourceId := r.PathValue("sourceId")

	source, err := api.db.LiveStreamSource.GetDto(sourceId)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJson(w, source)
}

// CreateSource handles POST /api/admin/sources
func (api *AdminApi) CreateSource(w http.ResponseWriter, r *http.Request) {
	var source types.LiveStreamSourceDto
	if err := json.NewDecoder(r.Body).Decode(&source); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if source.ProviderId == "" || source.ChannelUrl == "" {
		http.Error(w, "providerId and channelUrl are required", http.StatusBadRequest)
		return
	}

	fillStreamUrl(&source)

	if source.SourceId == "" {
		source.SourceId = hashSourceId(source.ProviderId, firstNonEmpty(source.SourceUrl, source.ChannelUrl))
	}

	if source.ChannelId != "" {
		exists, err := api.db.LiveStreamChannel.Exists(source.ChannelId)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !exists {
			http.Error(w, "channel not found", http.StatusBadRequest)
			return
		}
	}

	if err := api.db.LiveStreamSource.Insert(&source); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			http.Error(w, "this provider already has a source with that stream URL", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(source)
}

// UpdateSource handles PUT /api/admin/sources/{sourceId}
func (api *AdminApi) UpdateSource(w http.ResponseWriter, r *http.Request) {
	sourceId := r.PathValue("sourceId")

	var source types.LiveStreamSourceDto
	if err := json.NewDecoder(r.Body).Decode(&source); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if source.ChannelUrl == "" {
		http.Error(w, "channelUrl is required", http.StatusBadRequest)
		return
	}

	source.SourceId = sourceId
	fillStreamUrl(&source)

	if source.ChannelId != "" {
		exists, err := api.db.LiveStreamChannel.Exists(source.ChannelId)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !exists {
			http.Error(w, "channel not found", http.StatusBadRequest)
			return
		}
	}

	if err := api.db.LiveStreamSource.Update(&source); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(source)
}

// SetSourceBlacklisted handles PUT /api/admin/sources/{sourceId}/blacklist
// with {"blacklisted": true|false}. Blacklisting keeps a source out of every
// channel's master playlist for new playback sessions; it persists across
// restarts and is only lifted by an explicit un-blacklist here.
func (api *AdminApi) SetSourceBlacklisted(w http.ResponseWriter, r *http.Request) {
	sourceId := r.PathValue("sourceId")

	var body struct {
		Blacklisted bool `json:"blacklisted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// A manual toggle always records "manual" as the reason, and un-blacklisting
	// clears the persisted outage clock so the source gets a fresh 7-day window
	// instead of being re-blacklisted by the next cleanup run.
	updated, err := api.db.LiveStreamSource.SetBlacklisted(sourceId, body.Blacklisted, "manual")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !updated {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"sourceId": sourceId, "blacklisted": body.Blacklisted})
}

// DeleteSource handles DELETE /api/admin/sources/{sourceId}
func (api *AdminApi) DeleteSource(w http.ResponseWriter, r *http.Request) {
	sourceId := r.PathValue("sourceId")

	deleted, err := api.db.LiveStreamSource.Delete(sourceId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !deleted {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// fillStreamUrl splits a direct stream URL in channelUrl into sourceUrl (base)
// and sourceFile when neither was given, the same way the playlist import
// does, so manually added sources are playable.
func fillStreamUrl(source *types.LiveStreamSourceDto) {
	if source.SourceUrl != "" || source.SourceFile != "" {
		return
	}

	parsedURL, err := url.Parse(source.ChannelUrl)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return
	}

	source.SourceUrl = parsedURL.Scheme + "://" + parsedURL.Host + path.Dir(parsedURL.Path) + "/"
	source.SourceFile = path.Base(parsedURL.Path)
}

func hashSourceId(providerId, streamUrl string) string {
	sum := md5.Sum([]byte(providerId + "|" + streamUrl))
	return hex.EncodeToString(sum[:])
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}
