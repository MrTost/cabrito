insert into cabrito.formiga_task_schedule (task_id, cron_expr, enabled, updated_at)
values ($1, $2, $3, current_timestamp)
on conflict (task_id) do update
    set cron_expr  = excluded.cron_expr,
        enabled    = excluded.enabled,
        updated_at = excluded.updated_at
