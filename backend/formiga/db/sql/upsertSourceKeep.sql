insert into cabrito.formiga_source_keep (provider_id, source_ids, refreshed_at)
values ($1, $2, current_timestamp)
on conflict (provider_id) do update
    set source_ids   = excluded.source_ids,
        refreshed_at = excluded.refreshed_at