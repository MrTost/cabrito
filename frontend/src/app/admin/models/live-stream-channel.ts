import { LiveStreamSource } from './live-stream-source';

export interface LiveStreamChannel {
  channelId: string;
  channelName: string;
  channelNameAlt?: string;
  countryId?: string;
  city?: string;
  subdivision?: string;
  launched?: string;
  closed?: string;
  replacedBy?: string;
  customName?: string;
  logoUrl?: string;
  /** Only populated by list(); the devices this channel is currently exposed
   * on. */
  deviceIds?: string[];
}

export interface ChannelDetail extends LiveStreamChannel {
  sources: LiveStreamSource[];
}

export interface ChannelListResult {
  items: LiveStreamChannel[];
  total: number;
  page: number;
  pageSize: number;
}

export interface CountryOption {
  countryId: string;
  countryName: string;
}

export interface CategoryOption {
  categoryId: string;
  categoryName: string;
}

export type ChannelSort = 'name' | 'id' | 'country';
export type SortDir = 'asc' | 'desc';
export type HasSourcesFilter = 'all' | 'with' | 'without';
export type DeviceFilterMode = 'assigned' | 'unassigned';

export interface ChannelListQuery {
  search: string;
  country: string;
  category: string;
  hasSources: HasSourcesFilter;
  device: string;
  /** Only meaningful when `device` is set; defaults to "assigned" when omitted. */
  deviceMode?: DeviceFilterMode;
  sort: ChannelSort;
  dir: SortDir;
  page: number;
  pageSize: number;
}
