select channel_id,
       channel_name,
       COALESCE(channel_name_alt, '') as channel_name_alt,
       COALESCE(country_id, '')       as country_id,
       COALESCE(city, '')             as city,
       COALESCE(subdivision, '')      as subdivision,
       COALESCE(launched, '')         as launched,
       COALESCE(closed, '')           as closed,
       COALESCE(replaced_by, '')      as replaced_by,
       COALESCE(custom_name, '')      as custom_name,
       COALESCE(logo_url, '')         as logo_url
from cabrito.live_stream_channel
where channel_id = $1
