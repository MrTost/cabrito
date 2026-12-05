-- Durable health clock for the auto-blacklist / cleanup tasks. The
-- in-memory health tracker resets on restart, so the outage start is
-- persisted here: the proxy writes it when a failure streak crosses the
-- grace period and clears it on success; formiga's daily source-cleanup
-- task reads it to decide what has been down for 7+ days.
--
-- blacklist_reason says who blacklisted a source: 'manual' (the admin UI
-- toggle) or 'auto-unhealthy' (the cleanup task, after 7+ days down). NULL
-- when not blacklisted.
alter table cabrito.live_stream_source
    add column down_since timestamptz,
    add column blacklist_reason text;