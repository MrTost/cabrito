import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { FormField, form, required } from '@angular/forms/signals';
import { Subscription } from 'rxjs';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { LiveStreamSource } from '../models/live-stream-source';
import { SourceService } from '../services/source.service';
import { ConfirmButton } from '../shared/confirm-button';
import { errorMessage } from '../shared/error-message';

const PAGE_SIZE = 50;
/** Start loading the next page once the scroller has this many px left. */
const SCROLL_THRESHOLD_PX = 200;

@Component({
  selector: 'app-source-panel',
  imports: [FormField, ConfirmButton],
  templateUrl: './source-panel.html',
  styleUrl: './source-panel.scss'
})
export class SourcePanel {
  private readonly sourceService = inject(SourceService);

  channel = input<LiveStreamChannel | null>(null);
  playingId = input<string | null>(null);
  play = output<LiveStreamSource>();
  /** Emitted when a source is deleted, so the player can stop it. */
  removed = output<LiveStreamSource>();

  sources = signal<LiveStreamSource[]>([]);
  total = signal(0);
  page = signal(1);
  loading = signal(false);
  loadingMore = signal(false);
  error = signal('');
  /** When true, shows sources with no channel_id instead of the selected
   * channel's — e.g. ones the site-scraper or iptv-org-streams saved but
   * couldn't confidently match, waiting to be linked by hand. */
  showUnassigned = signal(false);

  hasMore = computed(() => this.sources().length < this.total());

  /** null = form closed, '' = adding a new source, otherwise the id being edited */
  editingId = signal<string | null>(null);
  showMore = signal(false);
  saving = signal(false);
  formError = signal('');

  model = signal(emptySource(''));
  sourceForm = form(this.model, (path) => {
    required(path.providerId, { message: 'Provider is required' });
    required(path.channelUrl, { message: 'Stream URL is required' });
  });

  private request?: Subscription;

  constructor() {
    effect(() => {
      const channel = this.channel();
      const unassigned = this.showUnassigned();
      untracked(() => {
        this.editingId.set(null);
        this.sources.set([]);
        this.total.set(0);
        this.error.set('');
        if (unassigned || channel) {
          this.reset();
        }
      });
    });
  }

  toggleUnassigned(): void {
    this.showUnassigned.update((value) => !value);
  }

  /** Reloads from page 1, replacing the list — call whenever the selected
   * channel or the unassigned toggle changes. */
  reset(): void {
    const unassigned = this.showUnassigned();
    const channel = this.channel();
    if (!unassigned && !channel) {
      return;
    }

    this.request?.unsubscribe();
    this.page.set(1);
    this.loading.set(true);
    this.error.set('');
    this.request = this.sourceService
      .list('', unassigned ? '' : channel!.channelId, unassigned, false, 1, PAGE_SIZE)
      .subscribe({
        next: (result) => {
          this.sources.set(result.items);
          this.total.set(result.total);
          this.loading.set(false);
        },
        error: (err) => {
          this.error.set(errorMessage(err, 'Failed to load sources'));
          this.loading.set(false);
        }
      });
  }

  /** Appends the next page. Called when the list is scrolled near the bottom. */
  loadMore(): void {
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }

    const unassigned = this.showUnassigned();
    const channel = this.channel();
    if (!unassigned && !channel) {
      return;
    }

    const nextPage = this.page() + 1;
    this.loadingMore.set(true);
    this.sourceService
      .list('', unassigned ? '' : channel!.channelId, unassigned, false, nextPage, PAGE_SIZE)
      .subscribe({
        next: (result) => {
          this.sources.update((sources) => [...sources, ...result.items]);
          this.total.set(result.total);
          this.page.set(nextPage);
          this.loadingMore.set(false);
        },
        error: (err) => {
          this.error.set(errorMessage(err, 'Failed to load more sources'));
          this.loadingMore.set(false);
        }
      });
  }

  onScroll(event: Event): void {
    const element = event.target as HTMLElement;
    const remaining = element.scrollHeight - element.scrollTop - element.clientHeight;
    if (remaining < SCROLL_THRESHOLD_PX) {
      this.loadMore();
    }
  }

  startAdd(): void {
    this.model.set(emptySource(this.channel()?.channelId ?? ''));
    this.sourceForm().reset();
    this.showMore.set(false);
    this.formError.set('');
    this.editingId.set('');
  }

  startEdit(source: LiveStreamSource): void {
    this.model.set({
      providerId: source.providerId,
      channelUrl: source.channelUrl,
      resolution: source.resolution ?? '',
      channelName: source.channelName ?? '',
      channelNum: source.channelNum ?? '',
      sourceUrl: source.sourceUrl ?? '',
      sourceFile: source.sourceFile ?? '',
      channelId: source.channelId ?? ''
    });
    this.sourceForm().reset();
    this.showMore.set(false);
    this.formError.set('');
    this.editingId.set(source.sourceId);
  }

  cancelEdit(): void {
    this.editingId.set(null);
  }

  save(event: Event): void {
    event.preventDefault();
    if (this.sourceForm().invalid()) {
      this.sourceForm().markAsTouched();
      return;
    }

    const editingId = this.editingId();
    const value = this.model();

    this.saving.set(true);
    this.formError.set('');

    const request = editingId
      ? this.sourceService.update(editingId, { sourceId: editingId, ...value })
      : this.sourceService.create({ sourceId: '', ...value });

    request.subscribe({
      next: () => {
        this.saving.set(false);
        this.editingId.set(null);
        this.reset();
      },
      error: (err) => {
        this.formError.set(errorMessage(err, 'Failed to save source'));
        this.saving.set(false);
      }
    });
  }

  toggleBlacklist(source: LiveStreamSource): void {
    this.sourceService.setBlacklisted(source.sourceId, !source.blacklisted).subscribe({
      next: () => this.reset(),
      error: (err) => this.error.set(errorMessage(err, 'Failed to update blacklist'))
    });
  }

  delete(source: LiveStreamSource): void {
    this.sourceService.delete(source.sourceId).subscribe({
      next: () => {
        if (this.editingId() === source.sourceId) {
          this.editingId.set(null);
        }
        this.removed.emit(source);
        this.reset();
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to delete source'))
    });
  }

  isPlayable(source: LiveStreamSource): boolean {
    return Boolean(source.sourceUrl || source.sourceFile);
  }
}

function emptySource(channelId: string) {
  return {
    providerId: '',
    channelUrl: '',
    resolution: '',
    channelName: '',
    channelNum: '',
    sourceUrl: '',
    sourceFile: '',
    channelId
  };
}
