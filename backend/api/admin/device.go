package admin

import (
	"cabrito/types"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// ListDevices handles GET /api/admin/devices
func (api *AdminApi) ListDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := api.db.LiveStreamDevice.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if devices == nil {
		devices = []types.LiveStreamDevice{}
	}

	writeJson(w, devices)
}

// CreateDevice handles POST /api/admin/devices
func (api *AdminApi) CreateDevice(w http.ResponseWriter, r *http.Request) {
	var device types.LiveStreamDevice
	if err := json.NewDecoder(r.Body).Decode(&device); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if device.DeviceName == "" {
		http.Error(w, "deviceName is required", http.StatusBadRequest)
		return
	}

	if device.DeviceId == "" {
		device.DeviceId = slugify(device.DeviceName)
	}
	if device.DeviceId == "" {
		http.Error(w, "deviceId is required", http.StatusBadRequest)
		return
	}

	if err := api.db.LiveStreamDevice.Create(&device); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			http.Error(w, "a device with that id already exists", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(device)
}

// UpdateDevice handles PUT /api/admin/devices/{deviceId}
func (api *AdminApi) UpdateDevice(w http.ResponseWriter, r *http.Request) {
	deviceId := r.PathValue("deviceId")

	var device types.LiveStreamDevice
	if err := json.NewDecoder(r.Body).Decode(&device); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if device.DeviceName == "" {
		http.Error(w, "deviceName is required", http.StatusBadRequest)
		return
	}

	updated, err := api.db.LiveStreamDevice.Update(deviceId, device.DeviceName, device.AutoIncludeCategories)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !updated {
		http.Error(w, "device not found", http.StatusNotFound)
		return
	}

	device.DeviceId = deviceId
	writeJson(w, device)
}

// DeleteDevice handles DELETE /api/admin/devices/{deviceId}. Channels keep
// existing otherwise, only their assignment to this device is removed (via
// the join table's ON DELETE CASCADE).
func (api *AdminApi) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	deviceId := r.PathValue("deviceId")

	deleted, err := api.db.LiveStreamDevice.Delete(deviceId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !deleted {
		http.Error(w, "device not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// AddChannelDevice handles POST /api/admin/channels/{channelId}/devices/{deviceId}
func (api *AdminApi) AddChannelDevice(w http.ResponseWriter, r *http.Request) {
	channelId := r.PathValue("channelId")
	deviceId := r.PathValue("deviceId")

	if err := api.db.LiveStreamChannelDevice.Add(channelId, deviceId); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			http.Error(w, "channel or device not found", http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// RemoveChannelDevice handles DELETE /api/admin/channels/{channelId}/devices/{deviceId}
func (api *AdminApi) RemoveChannelDevice(w http.ResponseWriter, r *http.Request) {
	channelId := r.PathValue("channelId")
	deviceId := r.PathValue("deviceId")

	if err := api.db.LiveStreamChannelDevice.Remove(channelId, deviceId); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

var slugifyNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(value string) string {
	slug := slugifyNonAlnum.ReplaceAllString(strings.ToLower(value), "-")
	return strings.Trim(slug, "-")
}
