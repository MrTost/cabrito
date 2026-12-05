update cabrito.live_stream_source
set blacklisted       = $2,
    blacklist_reason  = case when $2 then $3 else null end,
    down_since        = case when $2 then down_since else null end,
    updated_at        = current_timestamp
where source_id = $1