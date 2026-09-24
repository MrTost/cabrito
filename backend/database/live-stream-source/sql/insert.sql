insert into cabrito.live_stream_source (source_id, channel_id, country_id, lang_id, provider_id,
                                        channel_name, channel_num, channel_url, channel_country, channel_lang,
                                        source_url, source_file, resolution, scan_status)
values ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), $5,
        nullif($6, ''), nullif($7, ''), $8, nullif($9, ''), nullif($10, ''),
        nullif($11, ''), nullif($12, ''), nullif($13, ''), 'COMPLETED')
