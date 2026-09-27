select ch.channel_id,
       ch.channel_name,
       coalesce(ch.channel_name_alt, '') as channel_name_alt,
       coalesce(ch.country_id, '')       as country_id,
       coalesce(ch.city, '')             as city,
       coalesce(ch.subdivision, '')      as subdivision,
       coalesce(ch.launched, '')         as launched,
       coalesce(ch.closed, '')           as closed,
       coalesce(ch.replaced_by, '')      as replaced_by,
       coalesce(ch.custom_name, '')      as custom_name,
       coalesce(ch.logo_url, '')         as logo_url,
       coalesce((select array_agg(cd.device_id)
                 from cabrito.live_stream_channel_device cd
                 where cd.channel_id = ch.channel_id), '{}') as device_ids,
       count(*) over ()                  as total_count
from cabrito.live_stream_channel ch
where ($1 = ''
       or ch.channel_id ilike '%' || $1 || '%'
       or ch.channel_name ilike '%' || $1 || '%')
  and ($2 = '' or ch.country_id = $2)
  and ($3 = '' or exists(
      select 1
      from cabrito.live_stream_channel_category cc
      where cc.channel_id = ch.channel_id
        and cc.category_id = $3
  ))
  and ($4 = ''
       or ($4 = 'true' and exists(select 1 from cabrito.live_stream_source so where so.channel_id = ch.channel_id))
       or ($4 = 'false' and not exists(select 1 from cabrito.live_stream_source so where so.channel_id = ch.channel_id))
  )
  and ($7 = ''
       or ($8 <> 'unassigned' and exists(
           select 1
           from cabrito.live_stream_channel_device cd
           where cd.channel_id = ch.channel_id
             and cd.device_id = $7
       ))
       or ($8 = 'unassigned' and not exists(
           select 1
           from cabrito.live_stream_channel_device cd
           where cd.channel_id = ch.channel_id
             and cd.device_id = $7
       ))
  )
