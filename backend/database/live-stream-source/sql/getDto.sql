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
       COALESCE(scan_status, '')     as scan_status
from cabrito.live_stream_source
where source_id = $1
