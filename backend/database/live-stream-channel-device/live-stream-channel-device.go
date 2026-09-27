package live_stream_channel_device

import (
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

//go:embed sql/add.sql
var sqlAdd string

// Add assigns a channel to a device, so it shows up in that device's
// playlist. Idempotent: assigning an already-assigned channel is a no-op.
func (db *Persist) Add(channelId, deviceId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlAdd, channelId, deviceId)

	return err
}

//go:embed sql/remove.sql
var sqlRemove string

func (db *Persist) Remove(channelId, deviceId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlRemove, channelId, deviceId)

	return err
}
