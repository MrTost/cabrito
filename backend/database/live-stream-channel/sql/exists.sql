select exists(select 1 from cabrito.live_stream_channel where channel_id = $1)
