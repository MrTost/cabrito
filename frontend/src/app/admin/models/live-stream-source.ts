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
}

export interface SourceListResult {
  items: LiveStreamSource[];
  total: number;
  page: number;
  pageSize: number;
}
