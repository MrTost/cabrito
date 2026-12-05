-- Deletes every channel whose id starts with "<prefix>.%" and that has no
-- sources left, along with its category/language links. Used by the ppv
-- cleanup after stale sources are pruned: an ended event's channel would
-- otherwise linger as a source-less row and clutter the admin UI. The
-- channel<->device links cascade on their own.
with stale as (
    select ch.channel_id
    from cabrito.live_stream_channel ch
    where ch.channel_id like $1 || '.%'
      and not exists (
          select 1
          from cabrito.live_stream_source so
          where so.channel_id = ch.channel_id
      )
),
deleted_categories as (
    delete from cabrito.live_stream_channel_category
    where channel_id in (select channel_id from stale)
),
deleted_languages as (
    delete from cabrito.live_stream_channel_language
    where channel_id in (select channel_id from stale)
)
delete from cabrito.live_stream_channel
where channel_id in (select channel_id from stale)