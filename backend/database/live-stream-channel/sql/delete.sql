with deleted_categories as (
    delete from cabrito.live_stream_channel_category where channel_id = $1
),
     deleted_languages as (
         delete from cabrito.live_stream_channel_language where channel_id = $1
     )
delete from cabrito.live_stream_channel where channel_id = $1
