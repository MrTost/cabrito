update cabrito.live_stream_device
set device_name          = $2,
    auto_include_categories = $3
where device_id = $1