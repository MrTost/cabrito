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
}

export interface ChannelDetail extends LiveStreamChannel {
  sources: LiveStreamSource[];
}
