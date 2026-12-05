select source_id, provider_id, down_since
from cabrito.live_stream_source
where down_since is not null
  and down_since <= $1
order by down_since