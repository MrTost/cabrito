update cabrito.formiga_execution
set status      = $2,
    error       = $3,
    finished_at = current_timestamp
where execution_id = $1
