select source_id,
       COALESCE(channel_id, '')      as channel_id,
       COALESCE(country_id, '')      as country_id,
       COALESCE(lang_id, '')         as lang_id,
       provider_id,
       COALESCE(channel_name, '')    as channel_name,
       COALESCE(channel_num, '')     as channel_num,
       channel_url,
       COALESCE(channel_country, '') as channel_country,
       COALESCE(channel_lang, '')    as channel_lang,
       COALESCE(source_url, '')      as source_url,
       COALESCE(source_file, '')     as source_file,
       COALESCE(resolution, '')      as resolution,
       blacklisted,
       COALESCE(blacklist_reason, '') as blacklist_reason,
       COALESCE(to_char(down_since at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') as down_since,
       COALESCE(scan_status, '')     as scan_status,
       count(*) over ()              as total_count
from cabrito.live_stream_source
where ($1 = ''
       or source_id ilike '%' || $1 || '%'
       or channel_name ilike '%' || $1 || '%'
       or provider_id ilike '%' || $1 || '%')
  and ($2 = '' or channel_id = $2)
  and ($3 = false or channel_id is null)
  and ($6 = false or blacklisted)
order by channel_name, source_id
limit $4 offset $5
