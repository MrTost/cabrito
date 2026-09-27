import { Component, inject, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import { LiveStreamSource } from '../models/live-stream-source';
import { SourceService } from '../services/source.service';

@Component({
  selector: 'app-source-list',
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './source-list.html',
  styleUrl: './source-list.scss'
})
export class SourceList {
  private readonly sourceService = inject(SourceService);

  sources = signal<LiveStreamSource[]>([]);
  search = signal('');
  unassignedOnly = signal(false);
  loading = signal(false);
  error = signal('');

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.load());

    this.load();
  }

  toggleUnassignedOnly(): void {
    this.unassignedOnly.update((value) => !value);
    this.load();
  }

  load(): void {
    this.loading.set(true);
    this.error.set('');
    this.sourceService.list(this.search(), undefined, this.unassignedOnly()).subscribe({
      next: (sources) => {
        this.sources.set(sources);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to load sources');
        this.loading.set(false);
      }
    });
  }

  deleteSource(source: LiveStreamSource): void {
    if (!window.confirm(`Delete source "${source.sourceId}"?`)) {
      return;
    }

    this.sourceService.delete(source.sourceId).subscribe({
      next: () => this.load(),
      error: (err) => this.error.set(err?.error ?? 'Failed to delete source')
    });
  }

  statusBadge(source: LiveStreamSource): { cssClass: string; label: string } {
    if (source.scanStatus === 'COMPLETED') {
      return { cssClass: 'badge-open', label: 'ok' };
    }
    if (source.scanStatus) {
      return { cssClass: 'badge-closed', label: 'error' };
    }
    return { cssClass: 'badge-muted', label: 'unknown' };
  }
}
