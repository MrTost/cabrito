import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { ChannelDetail, LiveStreamChannel } from '../models/live-stream-channel';

@Injectable({ providedIn: 'root' })
export class ChannelService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/admin/channels';

  list(search: string): Observable<LiveStreamChannel[]> {
    const params = search ? new HttpParams().set('search', search) : new HttpParams();
    return this.http.get<LiveStreamChannel[]>(this.baseUrl, { params });
  }

  get(channelId: string): Observable<ChannelDetail> {
    return this.http.get<ChannelDetail>(`${this.baseUrl}/${channelId}`);
  }

  create(channel: LiveStreamChannel): Observable<LiveStreamChannel> {
    return this.http.post<LiveStreamChannel>(this.baseUrl, channel);
  }

  update(channelId: string, channel: LiveStreamChannel): Observable<LiveStreamChannel> {
    return this.http.put<LiveStreamChannel>(`${this.baseUrl}/${channelId}`, channel);
  }

  delete(channelId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${channelId}`);
  }
}
