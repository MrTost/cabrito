insert into cabrito.live_stream_channel (channel_id, channel_name, logo_url)
values ($1, $2, $3)
on conflict (channel_id)
    do update set channel_name = excluded.channel_name,
                  logo_url     = coalesce(excluded.logo_url, cabrito.live_stream_channel.logo_url)
