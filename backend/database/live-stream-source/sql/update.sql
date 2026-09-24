update cabrito.live_stream_source
set channel_id     = nullif($2, ''),
    country_id     = nullif($3, ''),
    lang_id        = nullif($4, ''),
    provider_id    = $5,
    channel_name   = nullif($6, ''),
    channel_num    = nullif($7, ''),
    channel_url    = $8,
    channel_country = nullif($9, ''),
    channel_lang   = nullif($10, ''),
    source_url     = nullif($11, ''),
    source_file    = nullif($12, ''),
    resolution     = nullif($13, ''),
    updated_at     = current_timestamp
where source_id = $1
