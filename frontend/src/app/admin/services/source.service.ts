import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { LiveStreamSource, SourceHealthMap, SourceListResult } from '../models/live-stream-source';

@Injectable({ providedIn: 'root' })
export class SourceService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/admin/sources';

  list(
    search: string,
    channelId?: string,
    unassigned?: boolean,
    blacklisted?: boolean,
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
    if (blacklisted) {
      params = params.set('blacklisted', 'true');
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

  /** Marks a source blacklisted (or un-blacklists it). Blacklisted sources
   * are kept out of the master playlist for new playback sessions. */
  setBlacklisted(sourceId: string, blacklisted: boolean): Observable<{ sourceId: string; blacklisted: boolean }> {
    return this.http.put<{ sourceId: string; blacklisted: boolean }>(
      `${this.baseUrl}/${sourceId}/blacklist`,
      { blacklisted }
    );
  }

  /** Health-tracker state of every source with a failure streak. Sources
   * absent from the response are healthy. */
  health(): Observable<SourceHealthMap> {
    return this.http.get<SourceHealthMap>('/api/live/stream/health');
  }
}
