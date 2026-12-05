package types

type LiveStreamDevice struct {
	DeviceId   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	// AutoIncludeCategories lists category ids whose channels appear in this
	// device's playlist without an explicit channel<->device link. Used for the
	// ephemeral ppv live events, which would otherwise need manual assignment
	// on every ingest run.
	AutoIncludeCategories []string `json:"autoIncludeCategories"`
}
