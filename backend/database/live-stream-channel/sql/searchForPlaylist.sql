select distinct ch.channel_id     as "channelId",
                case
                    when ch.custom_name is not null and ch.custom_name != '' then ch.custom_name
                    when ch.channel_name_alt is not null and ch.channel_name_alt != '' then ch.channel_name_alt
                    else ch.channel_name
                    end           as "channelName",
                ch.country_id     as "countryId",
                ch.logo_url       as "logoUrl",
                ch.event_start    as "eventStart",
                ch.event_end      as "eventEnd",
                cat.category_name as "categoryName"
from cabrito.live_stream_channel ch
         left join cabrito.live_stream_channel_category cc on cc.channel_id = ch.channel_id
         left join cabrito.live_stream_category cat on cat.category_id = cc.category_id
where (ch.closed is null or ch.closed = '')
  and (ch.replaced_by is null or ch.replaced_by = '')
  and exists(select 1 from cabrito.live_stream_source so where so.channel_id = ch.channel_id)
  and ($1 = '' or exists(
      select 1
      from cabrito.live_stream_device d
      where d.device_id = $1
        and (
            -- explicitly assigned to the device…
            exists(select 1
                   from cabrito.live_stream_channel_device cd
                   where cd.channel_id = ch.channel_id
                     and cd.device_id = $1)
                -- …or in one of the device's auto-include categories
                or exists(select 1
                          from unnest(d.auto_include_categories) as ac
                          where ac = cc.category_id)
        )
  ))
order by ch.channel_id