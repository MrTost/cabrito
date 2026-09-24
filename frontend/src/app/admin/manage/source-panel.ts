import { Component, effect, inject, input, output, signal, untracked } from '@angular/core';
import { FormField, form, required } from '@angular/forms/signals';
import { Subscription } from 'rxjs';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { LiveStreamSource } from '../models/live-stream-source';
import { SourceService } from '../services/source.service';
import { ConfirmButton } from '../shared/confirm-button';
import { errorMessage } from '../shared/error-message';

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
  loading = signal(false);
  error = signal('');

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
      untracked(() => {
        this.editingId.set(null);
        this.sources.set([]);
        this.error.set('');
        if (channel) {
          this.load();
        }
      });
    });
  }

  load(): void {
    const channel = this.channel();
    if (!channel) {
      return;
    }

    this.request?.unsubscribe();
    this.loading.set(true);
    this.error.set('');
    this.request = this.sourceService.list('', channel.channelId).subscribe({
      next: (sources) => {
        this.sources.set(sources);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(errorMessage(err, 'Failed to load sources'));
        this.loading.set(false);
      }
    });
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
        this.load();
      },
      error: (err) => {
        this.formError.set(errorMessage(err, 'Failed to save source'));
        this.saving.set(false);
      }
    });
  }

  delete(source: LiveStreamSource): void {
    this.sourceService.delete(source.sourceId).subscribe({
      next: () => {
        if (this.editingId() === source.sourceId) {
          this.editingId.set(null);
        }
        this.removed.emit(source);
        this.load();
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
