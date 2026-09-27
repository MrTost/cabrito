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

// ListSources handles GET /api/admin/sources?search=&channelId=&unassigned=
func (api *AdminApi) ListSources(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	channelId := r.URL.Query().Get("channelId")
	unassigned := r.URL.Query().Get("unassigned") == "true"

	sources, err := api.db.LiveStreamSource.List(search, channelId, unassigned)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if sources == nil {
		sources = []types.LiveStreamSourceDto{}
	}

	writeJson(w, sources)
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
