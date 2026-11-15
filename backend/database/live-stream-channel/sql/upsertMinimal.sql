insert into cabrito.live_stream_channel (channel_id, channel_name, logo_url, country_id, city)
values ($1, $2, $3, $4, $5)
on conflict (channel_id)
    do update set channel_name = excluded.channel_name,
                  logo_url     = coalesce(excluded.logo_url, cabrito.live_stream_channel.logo_url),
                  country_id   = coalesce(excluded.country_id, cabrito.live_stream_channel.country_id),
                  city         = coalesce(excluded.city, cabrito.live_stream_channel.city)
