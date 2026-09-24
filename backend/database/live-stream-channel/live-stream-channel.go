package live_stream_channel

import (
	"cabrito/types"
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

func (db *Persist) SearchForPlaylist() ([]types.PlaylistChannel, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlSearchForPlaylist)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	channelsById := make(map[string]*types.PlaylistChannel)
	var order []string

	for rows.Next() {
		var channelId, channelName string
		var countryId, logoUrl, categoryName *string

		if err := rows.Scan(&channelId, &channelName, &countryId, &logoUrl, &categoryName); err != nil {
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
		channels = append(channels, *channelsById[channelId])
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

//go:embed sql/upsertMinimal.sql
var sqlUpsertMinimal string

func (db *Persist) UpsertMinimal(channelId, channelName, logoUrl string) error {
	ctx := context.Background()

	var logoUrlParam interface{}
	if logoUrl != "" {
		logoUrlParam = logoUrl
	}

	_, err := db.pool.Exec(ctx, sqlUpsertMinimal, channelId, channelName, logoUrlParam)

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

func (db *Persist) List(search string, limit int) ([]types.LiveStreamChannel, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlList, search, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []types.LiveStreamChannel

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
			&channel.LogoUrl); err != nil {
			return nil, err
		}

		channels = append(channels, channel)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return channels, nil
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
