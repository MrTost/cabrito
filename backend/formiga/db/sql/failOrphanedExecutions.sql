update cabrito.formiga_execution
set status      = 'failed',
    error       = 'interrupted: formiga restarted while running',
    finished_at = current_timestamp
where status = 'running'
