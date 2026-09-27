import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import {
  ChannelDetail,
  ChannelListQuery,
  ChannelListResult,
  CategoryOption,
  CountryOption,
  LiveStreamChannel
} from '../models/live-stream-channel';

@Injectable({ providedIn: 'root' })
export class ChannelService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/admin/channels';

  list(query: ChannelListQuery): Observable<ChannelListResult> {
    let params = new HttpParams()
      .set('sort', query.sort)
      .set('dir', query.dir)
      .set('page', query.page)
      .set('pageSize', query.pageSize);
    if (query.search) {
      params = params.set('search', query.search);
    }
    if (query.country) {
      params = params.set('country', query.country);
    }
    if (query.category) {
      params = params.set('category', query.category);
    }
    if (query.hasSources !== 'all') {
      params = params.set('hasSources', query.hasSources === 'with' ? 'true' : 'false');
    }
    if (query.device) {
      params = params.set('device', query.device);
      if (query.deviceMode) {
        params = params.set('deviceMode', query.deviceMode);
      }
    }
    return this.http.get<ChannelListResult>(this.baseUrl, { params });
  }

  listCountries(): Observable<CountryOption[]> {
    return this.http.get<CountryOption[]>('/api/admin/countries');
  }

  listCategories(): Observable<CategoryOption[]> {
    return this.http.get<CategoryOption[]>('/api/admin/categories');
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

  addDevice(channelId: string, deviceId: string): Observable<void> {
    return this.http.post<void>(`${this.baseUrl}/${channelId}/devices/${deviceId}`, {});
  }

  removeDevice(channelId: string, deviceId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${channelId}/devices/${deviceId}`);
  }
}
