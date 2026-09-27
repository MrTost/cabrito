delete from cabrito.live_stream_source
where provider_id = $1
  and channel_id is null
  and not (source_id = any ($2))
