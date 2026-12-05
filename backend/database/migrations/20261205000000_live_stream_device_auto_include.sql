-- Devices can auto-include whole categories: a channel in any of the
-- device's auto_include_categories shows up in that device's playlist
-- without an explicit channel<->device link. Used for the ephemeral ppv
-- live events, which would otherwise need manual assignment every run.
alter table cabrito.live_stream_device
    add column auto_include_categories text[] not null default '{}';

-- The ppv event categories move under a "PPV | Events / <Type>" hierarchy
-- (ids ppv-events-<slug>); the old flat "PPV | <Type>" rows (and the
-- unused "PPV | 24/7 Streams" one) are dropped. The ppv ingest re-creates
-- the links under the new ids on its next run. PPV | 24/7 (ppv-247) stays.
delete from cabrito.live_stream_channel_category
where category_id like 'ppv-%' and category_id <> 'ppv-247';

delete from cabrito.live_stream_category
where category_id like 'ppv-%' and category_id <> 'ppv-247';