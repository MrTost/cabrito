select ch.channel_id,
       ch.channel_name,
       COALESCE(ch.channel_name_alt, '') as channel_name_alt,
       COALESCE(ch.country_id, '')       as country_id,
       COALESCE(ch.city, '')             as city,
       COALESCE(ch.subdivision, '')      as subdivision,
       COALESCE(ch.launched, '')         as launched,
       COALESCE(ch.closed, '')           as closed,
       COALESCE(ch.replaced_by, '')      as replaced_by,
       COALESCE(ch.custom_name, '')      as custom_name,
       COALESCE(ch.logo_url, '')         as logo_url
from cabrito.live_stream_channel ch
where ($1 = ''
       or ch.channel_id ilike '%' || $1 || '%'
       or ch.channel_name ilike '%' || $1 || '%')
order by lower(ch.channel_name), ch.channel_id
limit nullif($2::int, 0)
