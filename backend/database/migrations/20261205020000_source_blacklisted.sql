-- A manually blacklisted source is kept out of every channel's master
-- playlist for new playback sessions, regardless of its health-tracker
-- state. Unlike health-tracker down flags (in-memory, self-healing), this
-- persists across restarts and is only lifted by an explicit un-blacklist
-- in the admin UI.
alter table cabrito.live_stream_source
    add column blacklisted boolean not null default false;