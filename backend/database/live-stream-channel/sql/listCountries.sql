select distinct c.country_id, c.country_name
from cabrito.live_stream_channel ch
         join cabrito.country c on c.country_id = ch.country_id
order by c.country_name
