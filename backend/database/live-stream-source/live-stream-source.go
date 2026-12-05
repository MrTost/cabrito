package live_stream_source

import (
	"cabrito/types"
	"context"
	_ "embed"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"time"
)

type Persist struct {
	pool *pgxpool.Pool
}

func Create(pool *pgxpool.Pool) *Persist {
	return &Persist{
		pool: pool,
	}
}

//go:embed sql/getBySourceId.sql
var getBySourceIdSql string

func (db *Persist) GetBySourceId(sourceId string) (types.LiveStreamSource, error) {
	ctx := context.Background()

	var source types.LiveStreamSource

	err := db.pool.QueryRow(ctx, getBySourceIdSql, sourceId).Scan(
		&source.SourceId,
		&source.ProviderId,
		&source.LangId,
		&source.ChannelId,
		&source.ChannelName,
		&source.ChannelNum,
		&source.ChannelUrl,
		&source.SourceUrl,
		&source.SourceFile,
		&source.SourceHeaders,
		&source.SourceQuery,
		&source.SourceStreamKey,
		&source.Resolution,
		&source.Blacklisted,
	)

	return source, err
}

//go:embed sql/searchJson.sql
var sqlSearchJson string

func (db *Persist) SearchJson() ([]byte, error) {
	ctx := context.Background()

	var jsonData []byte

	err := db.pool.QueryRow(ctx, sqlSearchJson).Scan(&jsonData)

	return jsonData, err
}

//go:embed sql/getByChannelId.sql
var getByChannelIdSql string

func (db *Persist) GetByChannelId(channelId string) ([]types.LiveStreamSource, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, getByChannelIdSql, channelId)

	if err != nil {
		log.Fatalf("Error querying database: %v\n", err)
		return nil, err
	}
	defer rows.Close()

	var sources []types.LiveStreamSource

	for rows.Next() {
		var source types.LiveStreamSource

		err := rows.Scan(
			&source.SourceId,
			&source.ProviderId,
			&source.LangId,
			&source.ChannelId,
			&source.ChannelName,
			&source.ChannelNum,
			&source.ChannelUrl,
			&source.SourceUrl,
			&source.SourceFile,
			&source.SourceHeaders,
			&source.SourceQuery,
			&source.SourceStreamKey,
			&source.Resolution,
			&source.Blacklisted,
		)
		if err != nil {
			log.Fatalf("Error scanning row: %v\n", err)
			return nil, err
		}

		// Append the user to the slice
		sources = append(sources, source)
	}

	// Check for errors from iterating over rows
	if err := rows.Err(); err != nil {
		log.Fatalf("Error iterating rows: %v\n", err)
		return nil, err
	}

	return sources, err
}

//go:embed sql/scan-start.sql
var sqlScanStart string

func (db *Persist) ScanStart(providerId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlScanStart,
		providerId)
	if err != nil {
		log.Printf("Error saving scan start: %s", err)
		return err
	}

	return nil
}

//go:embed sql/scan_save_channel.sql
var sqlScanSaveChannel string

func (db *Persist) ScanSaveChannel(providerId string, channel *types.LiveStreamSource) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlScanSaveChannel,
		channel.SourceId,
		providerId,
		channel.ChannelName,
		channel.ChannelNum,
		channel.ChannelUrl,
		channel.ChannelCountry,
		channel.ChannelLang)
	if err != nil {
		log.Printf("Error saving the channel: %s", err)
		return err
	}

	return nil
}

//go:embed sql/scan_get_channel.sql
var sqlScanGetChannel string

func (db *Persist) ScanGetChannel(providerId string) (*types.LiveStreamSource, error) {
	var channel types.LiveStreamSource

	ctx := context.Background()

	err := db.pool.QueryRow(ctx, sqlScanGetChannel, providerId).Scan(
		&channel.SourceId,
		&channel.ProviderId,
		&channel.ChannelNum,
		&channel.ChannelName,
		&channel.ChannelUrl)

	return &channel, err
}

//go:embed sql/scan_save_source.sql
var sqlScanSaveSource string

func (db *Persist) ScanSaveSource(channel *types.LiveStreamSource, channelSourceErr error) error {
	ctx := context.Background()

	headersJson, err := json.Marshal(channel.SourceHeaders)
	if err != nil {
		log.Fatal(err)
	}

	queryParamsJson, err := json.Marshal(channel.SourceQuery)
	if err != nil {
		log.Fatal(err)
	}

	scanStatus := "COMPLETED"
	if channelSourceErr != nil {
		scanStatus = "ERROR: " + channelSourceErr.Error()
	}

	_, err = db.pool.Exec(
		ctx,
		sqlScanSaveSource,
		channel.SourceId,
		channel.SourceUrl,
		channel.SourceFile,
		headersJson,
		queryParamsJson,
		channel.SourceStreamKey,
		scanStatus)
	if err != nil {
		log.Printf("Error saving the channel source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/scan_save_source_mapping.sql
var sqlScanSaveSourceMapping string

func (db *Persist) ScanSaveSourceMapping(channel *types.LiveStreamSource, channelSourceErr error) error {
	ctx := context.Background()

	headersJson, err := json.Marshal(channel.SourceHeaders)
	if err != nil {
		log.Fatal(err)
	}

	queryParamsJson, err := json.Marshal(channel.SourceQuery)
	if err != nil {
		log.Fatal(err)
	}

	scanStatus := "COMPLETED"
	if channelSourceErr != nil {
		scanStatus = "ERROR: " + channelSourceErr.Error()
	}

	_, err = db.pool.Exec(
		ctx,
		sqlScanSaveSourceMapping,
		channel.SourceId,
		channel.ChannelId,
		channel.CountryId,
		channel.LangId,
		channel.SourceUrl,
		channel.SourceFile,
		headersJson,
		queryParamsJson,
		channel.SourceStreamKey,
		scanStatus)
	if err != nil {
		log.Printf("Error saving the channel source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/import_upsert.sql
var sqlImportUpsert string

func (db *Persist) ImportUpsert(source *types.LiveStreamSource) error {
	ctx := context.Background()

	headersJson, err := json.Marshal(source.SourceHeaders)
	if err != nil {
		return err
	}

	queryJson, err := json.Marshal(source.SourceQuery)
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(
		ctx,
		sqlImportUpsert,
		source.SourceId,
		source.ChannelId,
		source.ProviderId,
		source.ChannelName,
		source.ChannelUrl,
		source.SourceUrl,
		source.SourceFile,
		headersJson,
		queryJson,
		source.SourceStreamKey,
		source.Resolution,
		nullIfZero(source.LatencyMs))
	if err != nil {
		log.Printf("Error importing the source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/import_upsert_preserve_channel.sql
var sqlImportUpsertPreserveChannel string

// ImportUpsertPreserveChannel is like ImportUpsert, except it never
// overwrites an existing channel_id: once a source is linked to a channel —
// whether an automated match or a manual fix — later runs leave it alone.
// Only a still-unlinked (null channel_id) row adopts this call's match, if
// any. Meant for background ingestion where "no match" is a normal,
// resumable state, not a manual one-shot import.
func (db *Persist) ImportUpsertPreserveChannel(source *types.LiveStreamSource) error {
	ctx := context.Background()

	headersJson, err := json.Marshal(source.SourceHeaders)
	if err != nil {
		return err
	}

	queryJson, err := json.Marshal(source.SourceQuery)
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(
		ctx,
		sqlImportUpsertPreserveChannel,
		source.SourceId,
		source.ChannelId,
		source.ProviderId,
		source.ChannelName,
		source.ChannelUrl,
		source.SourceUrl,
		source.SourceFile,
		headersJson,
		queryJson,
		source.SourceStreamKey,
		source.Resolution,
		nullIfZero(source.LatencyMs))
	if err != nil {
		log.Printf("Error importing the source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/delete_stale_for_provider.sql
var sqlDeleteStaleForProvider string

func (db *Persist) DeleteStaleForProvider(providerId string, keepSourceIds []string) (int64, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDeleteStaleForProvider, providerId, keepSourceIds)
	if err != nil {
		log.Printf("Error deleting stale sources: %s", err)
		return 0, err
	}

	return tag.RowsAffected(), nil
}

//go:embed sql/delete_stale_unassigned_for_provider.sql
var sqlDeleteStaleUnassignedForProvider string

// DeleteStaleUnassignedForProvider is like DeleteStaleForProvider, but only
// ever removes sources with no channel_id. A source that's been linked to a
// channel — automatically or by hand — is never deleted by this cleanup,
// even if a later run can no longer verify it (a transient failure shouldn't
// destroy a link someone may have fixed by hand).
func (db *Persist) DeleteStaleUnassignedForProvider(providerId string, keepSourceIds []string) (int64, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDeleteStaleUnassignedForProvider, providerId, keepSourceIds)
	if err != nil {
		log.Printf("Error deleting stale unassigned sources: %s", err)
		return 0, err
	}

	return tag.RowsAffected(), nil
}

//go:embed sql/scan_end.sql
var sqlScanEnd string

func (db *Persist) ScanEnd(providerId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlScanEnd,
		providerId)
	if err != nil {
		log.Printf("Error saving scan end: %s", err)
		return err
	}

	return nil
}

//go:embed sql/getDto.sql
var sqlGetDto string

func (db *Persist) GetDto(sourceId string) (types.LiveStreamSourceDto, error) {
	ctx := context.Background()

	var source types.LiveStreamSourceDto

	err := db.pool.QueryRow(ctx, sqlGetDto, sourceId).Scan(
		&source.SourceId,
		&source.ChannelId,
		&source.CountryId,
		&source.LangId,
		&source.ProviderId,
		&source.ChannelName,
		&source.ChannelNum,
		&source.ChannelUrl,
		&source.ChannelCountry,
		&source.ChannelLang,
		&source.SourceUrl,
		&source.SourceFile,
		&source.Resolution,
		&source.Blacklisted,
		&source.BlacklistReason,
		&source.DownSince,
		&source.ScanStatus)

	return source, err
}

//go:embed sql/list.sql
var sqlList string

// List returns a page of sources matching search/channelId, plus the total
// number that match (ignoring limit/offset), for pagination. When unassigned
// is true, only sources with no channel_id are returned (channelId is
// ignored).
func (db *Persist) List(search, channelId string, unassigned, blacklistedOnly bool, limit, offset int) ([]types.LiveStreamSourceDto, int, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlList, search, channelId, unassigned, limit, offset, blacklistedOnly)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var sources []types.LiveStreamSourceDto
	var total int

	for rows.Next() {
		var source types.LiveStreamSourceDto

		if err := rows.Scan(
			&source.SourceId,
			&source.ChannelId,
			&source.CountryId,
			&source.LangId,
			&source.ProviderId,
			&source.ChannelName,
			&source.ChannelNum,
			&source.ChannelUrl,
			&source.ChannelCountry,
			&source.ChannelLang,
			&source.SourceUrl,
			&source.SourceFile,
			&source.Resolution,
			&source.Blacklisted,
			&source.BlacklistReason,
			&source.DownSince,
			&source.ScanStatus,
			&total); err != nil {
			return nil, 0, err
		}

		sources = append(sources, source)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return sources, total, nil
}

//go:embed sql/insert.sql
var sqlInsert string

func (db *Persist) Insert(source *types.LiveStreamSourceDto) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlInsert,
		source.SourceId,
		source.ChannelId,
		source.CountryId,
		source.LangId,
		source.ProviderId,
		source.ChannelName,
		source.ChannelNum,
		source.ChannelUrl,
		source.ChannelCountry,
		source.ChannelLang,
		source.SourceUrl,
		source.SourceFile,
		source.Resolution)
	if err != nil {
		log.Printf("Error inserting the source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/update.sql
var sqlUpdate string

func (db *Persist) Update(source *types.LiveStreamSourceDto) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlUpdate,
		source.SourceId,
		source.ChannelId,
		source.CountryId,
		source.LangId,
		source.ProviderId,
		source.ChannelName,
		source.ChannelNum,
		source.ChannelUrl,
		source.ChannelCountry,
		source.ChannelLang,
		source.SourceUrl,
		source.SourceFile,
		source.Resolution)
	if err != nil {
		log.Printf("Error updating the source: %s", err)
		return err
	}

	return nil
}

//go:embed sql/set_blacklist_reason.sql
var sqlSetBlacklistReason string

// SetBlacklisted marks a source blacklisted (kept out of the master playlist
// for new playback sessions) or not, recording who did it: "manual" (admin
// UI) or "auto-unhealthy" (the cleanup task, after 7+ days down). Unlisting
// also clears the persisted outage clock, so a source lifted by hand gets a
// fresh 7-day window instead of being re-blacklisted on the next cleanup.
func (db *Persist) SetBlacklisted(sourceId string, blacklisted bool, reason string) (bool, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlSetBlacklistReason, sourceId, blacklisted, reason)
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() > 0, nil
}

//go:embed sql/set_health_clock.sql
var sqlSetHealthClock string

// SetDownSince persists the start of a source's outage streak (the health
// tracker's in-memory clock, made restart-durable for the cleanup task).
// Update-only on purpose: an insert here would violate provider_id's
// not-null constraint for any source id the proxy doesn't have a full row
// for, and the clock is only ever meaningful for sources that already exist.
func (db *Persist) SetDownSince(sourceId string, since time.Time) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlSetHealthClock, sourceId, since)
	return err
}

//go:embed sql/clear_health_clock.sql
var sqlClearHealthClock string

// ClearDownSince clears a source's persisted outage clock — called when the
// source's next fetch succeeds.
func (db *Persist) ClearDownSince(sourceId string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlClearHealthClock, sourceId)
	return err
}

// AgingDownSource is a source whose persisted outage has lasted past the
// given cutoff — the cleanup task's input.
type AgingDownSource struct {
	SourceId   string
	ProviderId string
	DownSince  time.Time
}

//go:embed sql/selectAgingDownSources.sql
var sqlSelectAgingDownSources string

// SelectAgingDownSources returns every source whose down_since is at or
// before cutoff (i.e. it has been down that long, continuously).
func (db *Persist) SelectAgingDownSources(cutoff time.Time) ([]AgingDownSource, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlSelectAgingDownSources, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sources []AgingDownSource
	for rows.Next() {
		var source AgingDownSource
		if err := rows.Scan(&source.SourceId, &source.ProviderId, &source.DownSince); err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}

	return sources, rows.Err()
}

//go:embed sql/delete.sql
var sqlDelete string

func (db *Persist) Delete(sourceId string) (bool, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDelete, sourceId)
	if err != nil {
		log.Printf("Error deleting the source: %s", err)
		return false, err
	}

	return tag.RowsAffected() > 0, nil
}

//go:embed sql/delete_by_channel_id.sql
var sqlDeleteByChannelId string

func (db *Persist) DeleteByChannelId(channelId string) (int64, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDeleteByChannelId, channelId)
	if err != nil {
		log.Printf("Error deleting sources for channel: %s", err)
		return 0, err
	}

	return tag.RowsAffected(), nil
}

// nullIfZero returns nil for a zero latency, so "not measured" is stored as
// SQL NULL rather than a misleading literal 0ms.
func nullIfZero(latencyMs int) *int {
	if latencyMs == 0 {
		return nil
	}
	return &latencyMs
}
