create table cabrito.formiga_task_schedule
(
    task_id    varchar(64) not null
        constraint formiga_task_schedule_pk
            primary key,
    cron_expr  varchar(128),
    enabled    boolean     not null default true,
    updated_at timestamp   not null default current_timestamp
);

create table cabrito.formiga_execution
(
    execution_id varchar(36)  not null
        constraint formiga_execution_pk
            primary key,
    task_id      varchar(64)  not null,
    status       varchar(16)  not null,
    trigger      varchar(16)  not null,
    started_at   timestamp    not null default current_timestamp,
    finished_at  timestamp,
    error        text
);

create index formiga_execution_task_id_idx on cabrito.formiga_execution (task_id, started_at desc);

create table cabrito.formiga_execution_log
(
    execution_id varchar(36) not null
        constraint formiga_execution_log_execution_fk
            references cabrito.formiga_execution (execution_id)
            on delete cascade,
    seq          bigserial   not null,
    logged_at    timestamp   not null default current_timestamp,
    line         text        not null,
    constraint formiga_execution_log_pk
        primary key (execution_id, seq)
);
