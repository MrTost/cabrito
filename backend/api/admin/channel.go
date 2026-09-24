package admin

import (
	"cabrito/types"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// ListChannels handles GET /api/admin/channels?search=&limit= (limit 0 or
// omitted returns every match)
func (api *AdminApi) ListChannels(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")

	limit := 0
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			http.Error(w, "limit must be a non-negative integer", http.StatusBadRequest)
			return
		}
		limit = parsed
	}

	channels, err := api.db.LiveStreamChannel.List(search, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if channels == nil {
		channels = []types.LiveStreamChannel{}
	}

	writeJson(w, channels)
}

// GetChannel handles GET /api/admin/channels/{channelId}
func (api *AdminApi) GetChannel(w http.ResponseWriter, r *http.Request) {
	channelId := r.PathValue("channelId")

	channel, err := api.db.LiveStreamChannel.Get(channelId)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "channel not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sources, err := api.db.LiveStreamSource.List("", channelId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if sources == nil {
		sources = []types.LiveStreamSourceDto{}
	}

	writeJson(w, channelDetail{LiveStreamChannel: channel, Sources: sources})
}

// CreateChannel handles POST /api/admin/channels
func (api *AdminApi) CreateChannel(w http.ResponseWriter, r *http.Request) {
	var channel types.LiveStreamChannel
	if err := json.NewDecoder(r.Body).Decode(&channel); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if channel.ChannelId == "" || channel.ChannelName == "" {
		http.Error(w, "channelId and channelName are required", http.StatusBadRequest)
		return
	}

	if err := api.db.LiveStreamChannel.SaveFull(&channel); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(channel)
}

// UpdateChannel handles PUT /api/admin/channels/{channelId}
func (api *AdminApi) UpdateChannel(w http.ResponseWriter, r *http.Request) {
	channelId := r.PathValue("channelId")

	var channel types.LiveStreamChannel
	if err := json.NewDecoder(r.Body).Decode(&channel); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if channel.ChannelName == "" {
		http.Error(w, "channelName is required", http.StatusBadRequest)
		return
	}

	channel.ChannelId = channelId

	if err := api.db.LiveStreamChannel.SaveFull(&channel); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(channel)
}

// DeleteChannel handles DELETE /api/admin/channels/{channelId}. It removes the
// channel and any sources mapped to it.
func (api *AdminApi) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	channelId := r.PathValue("channelId")

	if _, err := api.db.LiveStreamSource.DeleteByChannelId(channelId); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	deleted, err := api.db.LiveStreamChannel.Delete(channelId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !deleted {
		http.Error(w, "channel not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type channelDetail struct {
	types.LiveStreamChannel
	Sources []types.LiveStreamSourceDto `json:"sources"`
}

func writeJson(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
