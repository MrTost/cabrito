package admin

import (
	live_stream_channel "cabrito/database/live-stream-channel"
	"cabrito/types"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const (
	defaultPageSize = 50
	maxPageSize     = 500
)

// ListChannels handles
// GET /api/admin/channels?search=&country=&category=&hasSources=&device=&deviceMode=&sort=&dir=&page=&pageSize=
func (api *AdminApi) ListChannels(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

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

	channels, total, err := api.db.LiveStreamChannel.List(live_stream_channel.ListParams{
		Search:     query.Get("search"),
		Country:    query.Get("country"),
		Category:   query.Get("category"),
		HasSources: query.Get("hasSources"),
		Device:     query.Get("device"),
		DeviceMode: query.Get("deviceMode"),
		Sort:       query.Get("sort"),
		Dir:        query.Get("dir"),
		Limit:      pageSize,
		Offset:     (page - 1) * pageSize,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if channels == nil {
		channels = []types.LiveStreamChannel{}
	}

	writeJson(w, channelListResult{Items: channels, Total: total, Page: page, PageSize: pageSize})
}

// ListCountries handles GET /api/admin/countries: the distinct countries
// actually used by at least one channel, for a filter dropdown.
func (api *AdminApi) ListCountries(w http.ResponseWriter, r *http.Request) {
	countries, err := api.db.LiveStreamChannel.ListCountries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if countries == nil {
		countries = []live_stream_channel.CountryOption{}
	}

	writeJson(w, countries)
}

// ListCategories handles GET /api/admin/categories: every category, for a
// filter dropdown.
func (api *AdminApi) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := api.db.LiveStreamCategory.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if categories == nil {
		categories = []types.IptvOrgCategory{}
	}

	writeJson(w, categories)
}

type channelListResult struct {
	Items    []types.LiveStreamChannel `json:"items"`
	Total    int                       `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"pageSize"`
}

func positiveIntParam(query url.Values, name string, fallback int) (int, error) {
	value := query.Get(name)
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid %s", name)
	}

	return parsed, nil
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

	// A single channel having more than 1000 sources is unrealistic, so this
	// is effectively "all of them" without needing real pagination here.
	sources, _, err := api.db.LiveStreamSource.List("", channelId, false, false, 1000, 0)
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
