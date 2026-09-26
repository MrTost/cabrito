import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { FormigaExecution, FormigaTask } from '../models/formiga-task';

@Injectable({ providedIn: 'root' })
export class FormigaService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = '/api/formiga';

  listTasks(): Observable<FormigaTask[]> {
    return this.http.get<FormigaTask[]>(`${this.baseUrl}/tasks`);
  }

  updateSchedule(taskId: string, cronExpr: string, enabled: boolean): Observable<FormigaTask> {
    return this.http.post<FormigaTask>(`${this.baseUrl}/tasks/${taskId}/schedule`, { cronExpr, enabled });
  }

  trigger(taskId: string): Observable<FormigaExecution> {
    return this.http.post<FormigaExecution>(`${this.baseUrl}/tasks/${taskId}/trigger`, {});
  }

  stop(taskId: string): Observable<{ stopped: boolean }> {
    return this.http.post<{ stopped: boolean }>(`${this.baseUrl}/tasks/${taskId}/stop`, {});
  }

  listExecutions(taskId: string, limit = 20): Observable<FormigaExecution[]> {
    const params = new HttpParams().set('limit', limit);
    return this.http.get<FormigaExecution[]>(`${this.baseUrl}/tasks/${taskId}/executions`, { params });
  }
}
