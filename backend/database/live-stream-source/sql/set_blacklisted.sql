update cabrito.live_stream_source
set blacklisted = $2,
    updated_at  = current_timestamp
where source_id = $1