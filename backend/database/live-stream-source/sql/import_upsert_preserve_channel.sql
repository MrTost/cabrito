INSERT INTO cabrito.live_stream_source (source_id, channel_id, provider_id, channel_name, channel_url,
                                        source_url, source_file, source_headers, source_query, source_stream_key,
                                        resolution, latency_ms, scan_status)
-- channel_id is a nullable FK: an empty string (our "no match" sentinel)
-- must become NULL here, or the FK check fails looking for a channel
-- literally named "".
VALUES ($1, nullif($2, ''), $3, $4, $5, $6, $7, $8, $9, $10, nullif($11, ''), $12, 'COMPLETED')
ON CONFLICT (source_id)
    -- Unlike import_upsert.sql, channel_id is never clobbered once set: a
    -- prior automated match or a manual reassignment both stick, and only a
    -- currently-unassigned (null) row picks up this run's match, if any.
    -- resolution/latency_ms are live-measured signal, not an assignment, so
    -- they always refresh to whatever this run just observed.
    DO UPDATE SET channel_id        = COALESCE(cabrito.live_stream_source.channel_id, EXCLUDED.channel_id),
                  provider_id       = EXCLUDED.provider_id,
                  channel_name      = EXCLUDED.channel_name,
                  channel_url       = EXCLUDED.channel_url,
                  source_url        = EXCLUDED.source_url,
                  source_file       = EXCLUDED.source_file,
                  source_headers    = EXCLUDED.source_headers,
                  source_query      = EXCLUDED.source_query,
                  source_stream_key = EXCLUDED.source_stream_key,
                  resolution        = EXCLUDED.resolution,
                  latency_ms        = EXCLUDED.latency_ms,
                  scan_status       = 'COMPLETED',
                  updated_at        = current_timestamp
