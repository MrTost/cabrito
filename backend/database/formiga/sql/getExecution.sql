select execution_id, task_id, status, trigger, started_at, finished_at, coalesce(error, '')
from cabrito.formiga_execution
where execution_id = $1
