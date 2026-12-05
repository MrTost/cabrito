-- The latest set of source ids each crawler provider still offers upstream,
-- persisted at the end of every ingest run. The daily source-cleanup task
-- reads it to tell "still offered upstream" (auto-blacklist after 7 days
-- down) from "gone from upstream" (delete after 7 days down). One row per
-- provider_id, overwritten each run; a provider whose ingest fails keeps its
-- previous row, so a transient failure never looks like "everything is gone".
create table cabrito.formiga_source_keep
(
    provider_id  varchar(64) not null
        constraint formiga_source_keep_pk
            primary key,
    source_ids   text[]      not null default '{}',
    refreshed_at timestamptz not null default current_timestamp
);