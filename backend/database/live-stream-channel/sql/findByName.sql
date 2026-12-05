select coalesce((
    select ch.channel_id
    from cabrito.live_stream_channel ch
    where lower(ch.channel_name) = lower($1)
    order by ch.channel_id
    limit 1
), '')
