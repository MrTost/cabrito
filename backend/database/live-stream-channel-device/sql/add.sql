insert into cabrito.live_stream_channel_device (channel_id, device_id)
values ($1, $2)
on conflict (channel_id, device_id) do nothing
