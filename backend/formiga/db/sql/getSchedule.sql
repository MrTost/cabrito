select cron_expr, enabled
from cabrito.formiga_task_schedule
where task_id = $1
