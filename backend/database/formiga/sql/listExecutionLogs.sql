select line
from cabrito.formiga_execution_log
where execution_id = $1
order by seq
