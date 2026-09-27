import { Component, computed, inject, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import { LiveStreamSource } from '../models/live-stream-source';
import { SourceService } from '../services/source.service';

const PAGE_SIZE = 50;
/** Start loading the next page once the window is scrolled to within this
 * many px of the bottom. */
const SCROLL_THRESHOLD_PX = 200;

@Component({
  selector: 'app-source-list',
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './source-list.html',
  styleUrl: './source-list.scss',
  // This page scrolls with the window (no bounded panel container), so
  // infinite scroll listens on the window rather than a template element.
  host: { '(window:scroll)': 'onScroll()' }
})
export class SourceList {
  private readonly sourceService = inject(SourceService);

  sources = signal<LiveStreamSource[]>([]);
  total = signal(0);
  page = signal(1);
  search = signal('');
  unassignedOnly = signal(false);
  loading = signal(false);
  loadingMore = signal(false);
  error = signal('');

  hasMore = computed(() => this.sources().length < this.total());

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.reset());

    this.reset();
  }

  toggleUnassignedOnly(): void {
    this.unassignedOnly.update((value) => !value);
    this.reset();
  }

  /** Reloads from page 1, replacing the list — call whenever the search
   * term or the unassigned filter changes. */
  reset(): void {
    this.page.set(1);
    this.loading.set(true);
    this.error.set('');
    this.sourceService.list(this.search(), undefined, this.unassignedOnly(), 1, PAGE_SIZE).subscribe({
      next: (result) => {
        this.sources.set(result.items);
        this.total.set(result.total);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to load sources');
        this.loading.set(false);
      }
    });
  }

  /** Appends the next page. Called when the window is scrolled near the
   * bottom. */
  loadMore(): void {
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }

    const nextPage = this.page() + 1;
    this.loadingMore.set(true);
    this.sourceService.list(this.search(), undefined, this.unassignedOnly(), nextPage, PAGE_SIZE).subscribe({
      next: (result) => {
        this.sources.update((sources) => [...sources, ...result.items]);
        this.total.set(result.total);
        this.page.set(nextPage);
        this.loadingMore.set(false);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to load more sources');
        this.loadingMore.set(false);
      }
    });
  }

  onScroll(): void {
    const remaining = document.documentElement.scrollHeight - window.innerHeight - window.scrollY;
    if (remaining < SCROLL_THRESHOLD_PX) {
      this.loadMore();
    }
  }

  deleteSource(source: LiveStreamSource): void {
    if (!window.confirm(`Delete source "${source.sourceId}"?`)) {
      return;
    }

    this.sourceService.delete(source.sourceId).subscribe({
      next: () => this.reset(),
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
