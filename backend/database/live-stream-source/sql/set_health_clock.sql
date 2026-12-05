insert into cabrito.live_stream_source (source_id, down_since)
values ($1, $2)
on conflict (source_id) do update
    set down_since = excluded.down_since