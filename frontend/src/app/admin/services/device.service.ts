import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { LiveStreamDevice } from '../models/live-stream-device';

@Injectable({ providedIn: 'root' })
export class DeviceService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/admin/devices';

  list(): Observable<LiveStreamDevice[]> {
    return this.http.get<LiveStreamDevice[]>(this.baseUrl);
  }

  create(device: LiveStreamDevice): Observable<LiveStreamDevice> {
    return this.http.post<LiveStreamDevice>(this.baseUrl, device);
  }

  update(deviceId: string, deviceName: string, autoIncludeCategories: string[]): Observable<LiveStreamDevice> {
    return this.http.put<LiveStreamDevice>(`${this.baseUrl}/${deviceId}`, {
      deviceName,
      autoIncludeCategories,
    });
  }

  delete(deviceId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${deviceId}`);
  }
}
