delete from cabrito.live_stream_channel_device
where channel_id = $1
  and device_id = $2
