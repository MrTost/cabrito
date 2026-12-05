package live_stream_channel_category

import (
	"context"
	_ "embed"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
)

type Persist struct {
	pool *pgxpool.Pool
}

func Create(pool *pgxpool.Pool) *Persist {
	return &Persist{
		pool: pool,
	}
}

//go:embed sql/save.sql
var saveSql string

func (db *Persist) Save(channelId string, categoryId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		saveSql,
		channelId,
		categoryId)
	if err != nil {
		log.Printf("Error saving the channel category: %s - %s: %s", channelId, categoryId, err)
		return err
	}

	return nil
}

//go:embed sql/unlink.sql
var sqlUnlink string

// Unlink removes a single channel↔category link, so an ended event drops out of
// its "PPV | <Category>" group without touching the channel row itself (the
// channel may reappear in a later event under the same group).
func (db *Persist) Unlink(channelId, categoryId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlUnlink,
		channelId,
		categoryId)
	return err
}
