package live_stream_device

import (
	"cabrito/types"
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Persist struct {
	pool *pgxpool.Pool
}

func Create(pool *pgxpool.Pool) *Persist {
	return &Persist{
		pool: pool,
	}
}

//go:embed sql/list.sql
var sqlList string

// List returns every device, for the Manage page's device picker (the table
// is expected to stay small: a handful of physical/app targets).
func (db *Persist) List() ([]types.LiveStreamDevice, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlList)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var devices []types.LiveStreamDevice
	for rows.Next() {
		var device types.LiveStreamDevice
		if err := rows.Scan(&device.DeviceId, &device.DeviceName, &device.AutoIncludeCategories); err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}

	return devices, rows.Err()
}

//go:embed sql/create.sql
var sqlCreate string

func (db *Persist) Create(device *types.LiveStreamDevice) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlCreate, device.DeviceId, device.DeviceName, nonNilCategories(device.AutoIncludeCategories))

	return err
}

//go:embed sql/update.sql
var sqlUpdate string

func (db *Persist) Update(deviceId, deviceName string, autoIncludeCategories []string) (bool, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlUpdate, deviceId, deviceName, nonNilCategories(autoIncludeCategories))
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() > 0, nil
}

// nonNilCategories keeps a nil category list from reaching pgx as NULL: the
// column is not null default '{}', and an empty array is the honest value for
// "no auto-include".
func nonNilCategories(categories []string) []string {
	if categories == nil {
		return []string{}
	}
	return categories
}

//go:embed sql/delete.sql
var sqlDelete string

func (db *Persist) Delete(deviceId string) (bool, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDelete, deviceId)
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() > 0, nil
}
