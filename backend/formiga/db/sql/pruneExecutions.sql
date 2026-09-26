delete from cabrito.formiga_execution
where task_id = $1
  and execution_id not in (
      select execution_id
      from cabrito.formiga_execution
      where task_id = $1
      order by started_at desc
      limit $2
  )
