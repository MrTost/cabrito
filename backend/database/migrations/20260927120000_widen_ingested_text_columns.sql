-- The iptv-org ingestion tasks pull large, uncurated real-world data, which
-- routinely exceeds the varchar limits these columns were given back when
-- everything was entered by hand. text has identical storage/performance to
-- varchar(n) in Postgres — the limit bought nothing but occasional failures
-- like "value too long for type character varying(255)".
alter table cabrito.live_stream_source
    alter column channel_url type text,
    alter column source_url type text,
    alter column source_file type text,
    alter column channel_name type text,
    alter column scan_status type text;

alter table cabrito.live_stream_channel
    alter column channel_name_alt type text,
    alter column city type text,
    alter column subdivision type text;
