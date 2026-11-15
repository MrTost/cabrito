-- Cities counterpart to the countries column. Tasks that create channels
-- from single pages (brightcove) use the row's countries/cities as channel
-- metadata copied onto the created channel, rather than the ingest
-- allowlist meaning the iptv-org tasks give them.
alter table cabrito.formiga_scrape_site
    add column cities jsonb not null default '[]';
