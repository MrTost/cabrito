select execution_id, task_id, status, trigger, started_at, finished_at, coalesce(error, '')
from cabrito.formiga_execution
where task_id = $1
order by started_at desc
limit $2
