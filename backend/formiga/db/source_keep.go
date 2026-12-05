package db

import (
	"context"
	_ "embed"
	"time"
)

// SourceKeep is one crawler provider's latest keep set: the source ids it
// still offers upstream, as of the last successful ingest run.
type SourceKeep struct {
	ProviderId  string
	SourceIds   []string
	RefreshedAt time.Time
}

//go:embed sql/upsertSourceKeep.sql
var sqlUpsertSourceKeep string

// UpsertSourceKeep records the source ids a provider's latest ingest run
// still offers upstream. Called at the end of every successful run, so a
// failed run leaves the previous row in place (a transient failure must
// never look like "everything is gone" to the cleanup task).
func (db *Persist) UpsertSourceKeep(providerId string, sourceIds []string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlUpsertSourceKeep, providerId, sourceIds)
	return err
}

//go:embed sql/listSourceKeep.sql
var sqlListSourceKeep string

// ListSourceKeep returns every provider's latest keep set.
func (db *Persist) ListSourceKeep() ([]SourceKeep, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListSourceKeep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keeps []SourceKeep
	for rows.Next() {
		var keep SourceKeep
		if err := rows.Scan(&keep.ProviderId, &keep.SourceIds, &keep.RefreshedAt); err != nil {
			return nil, err
		}
		keeps = append(keeps, keep)
	}

	return keeps, rows.Err()
}
