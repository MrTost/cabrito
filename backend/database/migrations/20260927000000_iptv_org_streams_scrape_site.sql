-- Public, purpose-built dataset like iptv-org/database, so this row is fine
-- to commit (unlike the html-scraper targets, seeded from a gitignored file).
insert into cabrito.formiga_scrape_site
    (site_id, name, base_url, category_paths, user_agent, provider_id, kind, countries, categories)
values
    (
        'iptv-org-streams',
        'IPTV-Org Streams',
        'https://raw.githubusercontent.com/iptv-org/iptv/master/streams',
        '[]',
        'cabrito/1.0 (+https://github.com/iptv-org/iptv ingest)',
        'iptv-org-streams',
        'iptv-org-streams',
        '["US","CA","GB"]',
        '[]'
    );
