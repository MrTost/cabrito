import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { LiveStreamSource, SourceListResult } from '../models/live-stream-source';

@Injectable({ providedIn: 'root' })
export class SourceService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/admin/sources';

  list(
    search: string,
    channelId?: string,
    unassigned?: boolean,
    page = 1,
    pageSize = 50
  ): Observable<SourceListResult> {
    let params = new HttpParams().set('page', page).set('pageSize', pageSize);
    if (search) {
      params = params.set('search', search);
    }
    if (channelId) {
      params = params.set('channelId', channelId);
    }
    if (unassigned) {
      params = params.set('unassigned', 'true');
    }
    return this.http.get<SourceListResult>(this.baseUrl, { params });
  }

  get(sourceId: string): Observable<LiveStreamSource> {
    return this.http.get<LiveStreamSource>(`${this.baseUrl}/${sourceId}`);
  }

  create(source: LiveStreamSource): Observable<LiveStreamSource> {
    return this.http.post<LiveStreamSource>(this.baseUrl, source);
  }

  update(sourceId: string, source: LiveStreamSource): Observable<LiveStreamSource> {
    return this.http.put<LiveStreamSource>(`${this.baseUrl}/${sourceId}`, source);
  }

  delete(sourceId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${sourceId}`);
  }
}
