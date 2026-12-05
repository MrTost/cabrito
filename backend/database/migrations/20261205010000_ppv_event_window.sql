-- PPV live events carry their own start/end window (unix seconds, from
-- api.ppv.st's starts_at/ends_at). The ppv ingest stores it on the event's
-- channel row so the XMLTV guide can emit <programme> entries with real
-- air times. NULL for every channel that isn't a timed ppv event (24/7
-- channels, iptv-org catalog, imports): they have no meaningful window.
alter table cabrito.live_stream_channel
    add column event_start bigint,
    add column event_end bigint;