-- Lets one cabrito.formiga_scrape_site table back more than one kind of
-- ingestion task: "kind" says which task owns a row (matches that task's
-- id), and countries/categories are optional allowlists a task can apply to
-- narrow what it ingests (empty array = no restriction).
alter table cabrito.formiga_scrape_site
    add column kind       varchar(64) not null default 'site-scraper',
    add column countries  jsonb       not null default '[]',
    add column categories jsonb       not null default '[]';

-- iptv-org/database is a public, purpose-built dataset for exactly this use
-- case, so unlike the html-scraper targets this row is fine to commit.
insert into cabrito.formiga_scrape_site
    (site_id, name, base_url, category_paths, user_agent, provider_id, kind, countries, categories)
values
    (
        'iptv-org-database',
        'IPTV-Org Database',
        'https://raw.githubusercontent.com/iptv-org/database/master/data',
        '[]',
        'cabrito/1.0 (+https://github.com/iptv-org/database ingest)',
        'iptv-org',
        'iptv-org-database',
        '["US","CA","GB"]',
        '[]'
    );
