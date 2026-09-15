INSERT INTO cabrito.live_stream_source (source_id, channel_id, provider_id, channel_name, channel_url,
                                        source_url, source_file, source_headers, source_query, source_stream_key,
                                        scan_status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'COMPLETED')
ON CONFLICT (source_id)
    DO UPDATE SET channel_id        = EXCLUDED.channel_id,
                  provider_id       = EXCLUDED.provider_id,
                  channel_name      = EXCLUDED.channel_name,
                  channel_url       = EXCLUDED.channel_url,
                  source_url        = EXCLUDED.source_url,
                  source_file       = EXCLUDED.source_file,
                  source_headers    = EXCLUDED.source_headers,
                  source_query      = EXCLUDED.source_query,
                  source_stream_key = EXCLUDED.source_stream_key,
                  scan_status       = 'COMPLETED',
                  updated_at        = current_timestamp
