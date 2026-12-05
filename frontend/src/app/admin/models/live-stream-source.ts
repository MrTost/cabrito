export interface LiveStreamSource {
  sourceId: string;
  channelId?: string;
  countryId?: string;
  langId?: string;
  providerId: string;
  channelName?: string;
  channelNum?: string;
  channelUrl: string;
  channelCountry?: string;
  channelLang?: string;
  sourceUrl?: string;
  sourceFile?: string;
  resolution?: string;
  scanStatus?: string;
  blacklisted?: boolean;
  /** Who blacklisted it: 'manual' (admin UI) or 'auto-unhealthy' (the
   * cleanup task, after 7+ days down). */
  blacklistReason?: string;
  /** When the current outage started (ISO 8601); absent when healthy. */
  downSince?: string;
}

/** Health-tracker state of one source, as reported by
 * GET /api/live/stream/health. Sources absent from the response are ok. */
export interface SourceHealth {
  /** "failing" = failure streak in progress, "down" = kept out of new
   * playback sessions. */
  state: 'failing' | 'down';
  /** When the current failure streak started (ISO 8601). */
  since?: string;
}

/** Map of sourceId -> health, only containing sources with a failure
 * streak. */
export type SourceHealthMap = Record<string, SourceHealth>;

export interface SourceListResult {
  items: LiveStreamSource[];
  total: number;
  page: number;
  pageSize: number;
}
