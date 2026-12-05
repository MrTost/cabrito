package live_stream_channel

import (
	"cabrito/types"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"sort"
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

func (db *Persist) Save(channel *types.IptvOrgChannel) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		saveSql,
		channel.Id,
		channel.Name,
		channel.AltNames,
		channel.Country,
		channel.City,
		channel.Subdivision,
		channel.Launched,
		channel.Closed,
		channel.Replaced_by)
	if err != nil {
		log.Printf("Error saving the channel: %s", err)
		return err
	}

	return nil
}

//go:embed sql/searchJson.sql
var sqlSearchJson string

func (db *Persist) SearchJson(categoryId string) ([]byte, error) {
	ctx := context.Background()

	var jsonData []byte

	// todo: implement profile feature and replace hard-coded id
	err := db.pool.QueryRow(ctx, sqlSearchJson, categoryId).Scan(&jsonData)

	return jsonData, err
}

//go:embed sql/searchForPlaylist.sql
var sqlSearchForPlaylist string

// SearchForPlaylist returns the channels to include in the exported M3U8.
// deviceId, when non-empty, restricts this to channels assigned to that
// device; empty returns every channel with at least one source, as before.
//
// Each channel carries at most one category: the alphabetically-first of its
// linked categories. Clients like UHF render group-title as a single group,
// so a channel with several categories would otherwise land in a combined
// "A | B" group instead of any real one.
func (db *Persist) SearchForPlaylist(deviceId string) ([]types.PlaylistChannel, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlSearchForPlaylist, deviceId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	channelsById := make(map[string]*types.PlaylistChannel)
	var order []string

	for rows.Next() {
		var channelId, channelName string
		var countryId, logoUrl, categoryName *string
		var eventStart, eventEnd *int64

		if err := rows.Scan(&channelId, &channelName, &countryId, &logoUrl, &eventStart, &eventEnd, &categoryName); err != nil {
			return nil, err
		}

		channel, exists := channelsById[channelId]
		if !exists {
			channel = &types.PlaylistChannel{
				ChannelId:   channelId,
				ChannelName: channelName,
			}
			if countryId != nil {
				channel.CountryId = *countryId
			}
			if logoUrl != nil {
				channel.LogoUrl = *logoUrl
			}
			channel.EventStart = eventStart
			channel.EventEnd = eventEnd
			channelsById[channelId] = channel
			order = append(order, channelId)
		}

		if categoryName != nil {
			channel.Categories = append(channel.Categories, *categoryName)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	channels := make([]types.PlaylistChannel, 0, len(order))
	for _, channelId := range order {
		channel := channelsById[channelId]
		if len(channel.Categories) > 1 {
			sort.Strings(channel.Categories)
			channel.Categories = channel.Categories[:1]
		}
		channels = append(channels, *channel)
	}

	return channels, nil
}

//go:embed sql/exists.sql
var sqlExists string

func (db *Persist) Exists(channelId string) (bool, error) {
	ctx := context.Background()

	var exists bool
	err := db.pool.QueryRow(ctx, sqlExists, channelId).Scan(&exists)

	return exists, err
}

//go:embed sql/findByName.sql
var sqlFindByName string

// FindByName returns the id of the first channel whose name matches
// case-insensitively, or ("", false) when none. The ppv 24/7 attach uses it to
// link a ppv channel onto an existing one instead of creating a duplicate.
func (db *Persist) FindByName(channelName string) (string, bool, error) {
	ctx := context.Background()

	var channelId string
	err := db.pool.QueryRow(ctx, sqlFindByName, channelName).Scan(&channelId)
	if errors.Is(err, pgx.ErrNoRows) {
		// No match is a normal outcome, not an error: the found bool says so.
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	return channelId, channelId != "", nil
}

//go:embed sql/upsertMinimal.sql
var sqlUpsertMinimal string

// UpsertMinimal creates the channel if it's missing and refreshes its
// display name; logoUrl/countryId/city are only written when non-empty, so
// a task that doesn't know them leaves whatever is already stored in place
// (e.g. a value set by hand through the admin UI).
func (db *Persist) UpsertMinimal(channelId, channelName, logoUrl, countryId, city string) error {
	ctx := context.Background()

	var logoUrlParam, countryIdParam, cityParam interface{}
	if logoUrl != "" {
		logoUrlParam = logoUrl
	}
	if countryId != "" {
		countryIdParam = countryId
	}
	if city != "" {
		cityParam = city
	}

	_, err := db.pool.Exec(ctx, sqlUpsertMinimal, channelId, channelName, logoUrlParam, countryIdParam, cityParam)

	return err
}

//go:embed sql/setEventWindow.sql
var sqlSetEventWindow string

// SetEventWindow stores a timed live event's air window (unix seconds) on its
// channel row, so the XMLTV guide can emit <programme> entries for it. Only the
// ppv ingest calls this; other channels keep NULL/NULL.
func (db *Persist) SetEventWindow(channelId string, startsAt, endsAt int64) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlSetEventWindow, channelId, startsAt, endsAt)
	return err
}

//go:embed sql/get.sql
var sqlGet string

func (db *Persist) Get(channelId string) (types.LiveStreamChannel, error) {
	ctx := context.Background()

	var channel types.LiveStreamChannel

	err := db.pool.QueryRow(ctx, sqlGet, channelId).Scan(
		&channel.ChannelId,
		&channel.ChannelName,
		&channel.ChannelNameAlt,
		&channel.CountryId,
		&channel.City,
		&channel.Subdivision,
		&channel.Launched,
		&channel.Closed,
		&channel.ReplacedBy,
		&channel.CustomName,
		&channel.LogoUrl)

	return channel, err
}

//go:embed sql/list.sql
var sqlList string

// listSortColumns allowlists what ListParams.Sort may select, so it's safe
// to interpolate the matched value into the query string below.
var listSortColumns = map[string]string{
	"name":    "lower(ch.channel_name)",
	"id":      "ch.channel_id",
	"country": "ch.country_id",
}

type ListParams struct {
	Search   string
	Country  string
	Category string
	// HasSources is "" (no filter), "true" (only channels with at least one
	// source) or "false" (only channels with none).
	HasSources string
	// Device is "" (no filter) or a device id, filtered per DeviceMode.
	Device string
	// DeviceMode is "" or "assigned" (channel must be assigned to Device) or
	// "unassigned" (channel must NOT be assigned to Device). Ignored when
	// Device is "".
	DeviceMode string
	Sort       string // one of listSortColumns' keys; defaults to "name"
	Dir        string // "asc" or "desc"; defaults to "asc"
	Limit      int
	Offset     int
}

// List returns a page of channels matching the given filters, plus the total
// number of channels that match (ignoring Limit/Offset), for pagination.
func (db *Persist) List(params ListParams) ([]types.LiveStreamChannel, int, error) {
	ctx := context.Background()

	column, ok := listSortColumns[params.Sort]
	if !ok {
		column = listSortColumns["name"]
	}
	direction := "asc"
	if params.Dir == "desc" {
		direction = "desc"
	}

	// column/direction come from the allowlist above, never straight from
	// the request, so interpolating them here doesn't open up injection.
	query := sqlList + fmt.Sprintf(" order by %s %s, ch.channel_id asc limit $5 offset $6", column, direction)

	rows, err := db.pool.Query(ctx, query,
		params.Search, params.Country, params.Category, params.HasSources,
		params.Limit, params.Offset, params.Device, params.DeviceMode)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var channels []types.LiveStreamChannel
	var total int

	for rows.Next() {
		var channel types.LiveStreamChannel

		if err := rows.Scan(
			&channel.ChannelId,
			&channel.ChannelName,
			&channel.ChannelNameAlt,
			&channel.CountryId,
			&channel.City,
			&channel.Subdivision,
			&channel.Launched,
			&channel.Closed,
			&channel.ReplacedBy,
			&channel.CustomName,
			&channel.LogoUrl,
			&channel.DeviceIds,
			&total); err != nil {
			return nil, 0, err
		}

		channels = append(channels, channel)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return channels, total, nil
}

//go:embed sql/listCountries.sql
var sqlListCountries string

type CountryOption struct {
	CountryId   string `json:"countryId"`
	CountryName string `json:"countryName"`
}

// ListCountries returns the distinct countries actually used by at least one
// channel, for a filter dropdown (the full country table has ~250 rows,
// most with no channels at all).
func (db *Persist) ListCountries() ([]CountryOption, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListCountries)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var countries []CountryOption
	for rows.Next() {
		var country CountryOption
		if err := rows.Scan(&country.CountryId, &country.CountryName); err != nil {
			return nil, err
		}
		countries = append(countries, country)
	}

	return countries, rows.Err()
}

//go:embed sql/saveFull.sql
var sqlSaveFull string

func (db *Persist) SaveFull(channel *types.LiveStreamChannel) error {
	ctx := context.Background()

	_, err := db.pool.Exec(
		ctx,
		sqlSaveFull,
		channel.ChannelId,
		channel.ChannelName,
		channel.ChannelNameAlt,
		channel.CountryId,
		channel.City,
		channel.Subdivision,
		channel.Launched,
		channel.Closed,
		channel.ReplacedBy,
		channel.CustomName,
		channel.LogoUrl)
	if err != nil {
		log.Printf("Error saving the channel: %s", err)
		return err
	}

	return nil
}

//go:embed sql/delete.sql
var sqlDelete string

func (db *Persist) Delete(channelId string) (bool, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDelete, channelId)
	if err != nil {
		log.Printf("Error deleting the channel: %s", err)
		return false, err
	}

	return tag.RowsAffected() > 0, nil
}

//go:embed sql/deleteSourcelessByPrefix.sql
var sqlDeleteSourcelessByPrefix string

// DeleteSourcelessByPrefix removes every channel whose id starts with
// "<prefix>.%" and that has no sources, plus its category/language links.
// Returns how many channels were deleted. Used by the ppv cleanup so an ended
// event's channel doesn't linger as a source-less row in the admin UI.
func (db *Persist) DeleteSourcelessByPrefix(prefix string) (int64, error) {
	ctx := context.Background()

	tag, err := db.pool.Exec(ctx, sqlDeleteSourcelessByPrefix, prefix)
	if err != nil {
		return 0, err
	}

	return tag.RowsAffected(), nil
}
