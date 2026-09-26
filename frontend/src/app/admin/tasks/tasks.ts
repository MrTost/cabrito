import { DatePipe } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { interval, startWith, switchMap } from 'rxjs';

import { ExecutionStatus, FormigaExecution, FormigaTask } from '../models/formiga-task';
import { FormigaService } from '../services/formiga.service';
import { LogPanel } from '../shared/log-panel';
import { errorMessage } from '../shared/error-message';

const POLL_INTERVAL_MS = 4000;

interface ScheduleDraft {
  cronExpr: string;
  enabled: boolean;
}

@Component({
  selector: 'app-tasks',
  imports: [DatePipe, LogPanel],
  templateUrl: './tasks.html',
  styleUrl: './tasks.scss'
})
export class Tasks {
  private readonly formigaService = inject(FormigaService);

  tasks = signal<FormigaTask[]>([]);
  loading = signal(true);
  error = signal('');

  /** taskId currently mid-request, so its buttons can be disabled. */
  busyTaskId = signal<string | null>(null);

  scheduleDrafts = signal<Record<string, ScheduleDraft>>({});

  selectedTaskId = signal<string | null>(null);
  executions = signal<FormigaExecution[]>([]);
  executionsError = signal('');
  selectedExecutionId = signal<string | null>(null);

  selectedTask = computed(() => this.tasks().find((task) => task.taskId === this.selectedTaskId()) ?? null);

  logHeading = computed(() => {
    const executionId = this.selectedExecutionId();
    return executionId ? `Execution log — ${executionId}` : 'Formiga log';
  });

  logEndpoint = computed(() => {
    const executionId = this.selectedExecutionId();
    return executionId ? `/api/formiga/executions/${executionId}/logs` : '/api/formiga/logs';
  });

  constructor() {
    interval(POLL_INTERVAL_MS)
      .pipe(startWith(0), switchMap(() => this.formigaService.listTasks()), takeUntilDestroyed())
      .subscribe({
        next: (tasks) => {
          this.tasks.set(tasks);
          this.loading.set(false);
          this.error.set('');
          this.seedDrafts(tasks);
        },
        error: (err) => {
          this.loading.set(false);
          this.error.set(errorMessage(err, 'Failed to load tasks'));
        }
      });
  }

  draftFor(taskId: string): ScheduleDraft {
    return this.scheduleDrafts()[taskId] ?? { cronExpr: '', enabled: true };
  }

  isRunning(task: FormigaTask): boolean {
    return task.lastExecution?.status === 'running';
  }

  statusBadgeClass(status: ExecutionStatus): string {
    switch (status) {
      case 'running':
        return 'badge-muted';
      case 'succeeded':
        return 'badge-open';
      case 'failed':
        return 'badge-closed';
      case 'stopped':
        return 'badge-closed';
      default:
        return 'badge-muted';
    }
  }

  onCronInput(taskId: string, event: Event): void {
    const cronExpr = (event.target as HTMLInputElement).value;
    this.scheduleDrafts.update((drafts) => ({ ...drafts, [taskId]: { ...this.draftFor(taskId), cronExpr } }));
  }

  onEnabledToggle(taskId: string, event: Event): void {
    const enabled = (event.target as HTMLInputElement).checked;
    this.scheduleDrafts.update((drafts) => ({ ...drafts, [taskId]: { ...this.draftFor(taskId), enabled } }));
  }

  saveSchedule(taskId: string): void {
    const draft = this.draftFor(taskId);
    this.busyTaskId.set(taskId);
    this.error.set('');

    this.formigaService.updateSchedule(taskId, draft.cronExpr, draft.enabled).subscribe({
      next: (task) => {
        this.busyTaskId.set(null);
        this.replaceTask(task);
      },
      error: (err) => {
        this.busyTaskId.set(null);
        this.error.set(errorMessage(err, 'Failed to save schedule'));
      }
    });
  }

  trigger(taskId: string): void {
    this.busyTaskId.set(taskId);
    this.error.set('');

    this.formigaService.trigger(taskId).subscribe({
      next: () => {
        this.busyTaskId.set(null);
        this.refreshTasks();
        if (this.selectedTaskId() === taskId) {
          this.loadExecutions(taskId);
        }
      },
      error: (err) => {
        this.busyTaskId.set(null);
        this.error.set(errorMessage(err, 'Failed to trigger task'));
      }
    });
  }

  stop(taskId: string): void {
    this.busyTaskId.set(taskId);
    this.error.set('');

    this.formigaService.stop(taskId).subscribe({
      next: () => {
        this.busyTaskId.set(null);
        this.refreshTasks();
      },
      error: (err) => {
        this.busyTaskId.set(null);
        this.error.set(errorMessage(err, 'Failed to stop task'));
      }
    });
  }

  selectTask(task: FormigaTask): void {
    if (this.selectedTaskId() === task.taskId) {
      return;
    }

    this.selectedTaskId.set(task.taskId);
    this.selectedExecutionId.set(null);
    this.loadExecutions(task.taskId);
  }

  selectExecution(execution: FormigaExecution): void {
    this.selectedExecutionId.set(execution.executionId);
  }

  showGlobalLog(): void {
    this.selectedExecutionId.set(null);
  }

  private loadExecutions(taskId: string): void {
    this.executionsError.set('');

    this.formigaService.listExecutions(taskId).subscribe({
      next: (executions) => this.executions.set(executions),
      error: (err) => this.executionsError.set(errorMessage(err, 'Failed to load executions'))
    });
  }

  private refreshTasks(): void {
    this.formigaService.listTasks().subscribe({
      next: (tasks) => {
        this.tasks.set(tasks);
        this.seedDrafts(tasks);
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to load tasks'))
    });
  }

  private replaceTask(task: FormigaTask): void {
    this.tasks.update((tasks) => tasks.map((existing) => (existing.taskId === task.taskId ? task : existing)));
    this.scheduleDrafts.update((drafts) => ({
      ...drafts,
      [task.taskId]: { cronExpr: task.cronExpr, enabled: task.enabled }
    }));
  }

  private seedDrafts(tasks: FormigaTask[]): void {
    this.scheduleDrafts.update((drafts) => {
      const next = { ...drafts };
      for (const task of tasks) {
        // Don't clobber an in-progress edit with a background refresh.
        if (!(task.taskId in next)) {
          next[task.taskId] = { cronExpr: task.cronExpr, enabled: task.enabled };
        }
      }
      return next;
    });
  }
}
