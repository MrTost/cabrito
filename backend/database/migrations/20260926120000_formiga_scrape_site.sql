-- Schema only. Which sites to scrape is operational data, not code: seed
-- rows are applied by hand from backend/.secret/scrape-sites.sql (gitignored,
-- never committed), the same way backend/config.json is kept out of git.
create table cabrito.formiga_scrape_site
(
    site_id        varchar(64)  not null
        constraint formiga_scrape_site_pk
            primary key,
    name           varchar(255) not null,
    base_url       varchar(255) not null,
    category_paths jsonb        not null default '[]',
    user_agent     varchar(255) not null,
    provider_id    varchar(64)  not null,
    enabled        boolean      not null default true,
    updated_at     timestamp    not null default current_timestamp
);
