create table cabrito.live_stream_device
(
    device_id   varchar(64) not null
        constraint live_stream_device_pk
            primary key,
    device_name varchar(128) not null
);

create table cabrito.live_stream_channel_device
(
    channel_id varchar(96) not null
        constraint live_stream_channel_device_fk1
            references cabrito.live_stream_channel
            on delete cascade,
    device_id  varchar(64) not null
        constraint live_stream_channel_device_fk2
            references cabrito.live_stream_device
            on delete cascade,
    constraint live_stream_channel_device_pk
        primary key (channel_id, device_id)
);
