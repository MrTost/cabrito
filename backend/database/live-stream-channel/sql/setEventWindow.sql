-- Stores a timed event's air window (unix seconds) on its channel row. Only
-- the ppv ingest calls this; every other channel keeps NULL/NULL.
update cabrito.live_stream_channel
set event_start = $2,
    event_end   = $3
where channel_id = $1