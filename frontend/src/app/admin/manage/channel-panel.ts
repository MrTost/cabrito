import { Component, inject, input, output, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { FormField, disabled, form, maxLength, required } from '@angular/forms/signals';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { ChannelService } from '../services/channel.service';
import { ConfirmButton } from '../shared/confirm-button';
import { errorMessage } from '../shared/error-message';

const PAGE_SIZE = 200;

@Component({
  selector: 'app-channel-panel',
  imports: [FormField, ConfirmButton],
  templateUrl: './channel-panel.html',
  styleUrl: './channel-panel.scss'
})
export class ChannelPanel {
  private readonly channelService = inject(ChannelService);

  selectedId = input<string | null>(null);
  selected = output<LiveStreamChannel | null>();
  saved = output<LiveStreamChannel>();

  channels = signal<LiveStreamChannel[]>([]);
  hasMore = signal(false);
  search = signal('');
  loading = signal(false);
  error = signal('');

  /** null = form closed, '' = adding a new channel, otherwise the id being edited */
  editingId = signal<string | null>(null);
  showMore = signal(false);
  saving = signal(false);
  formError = signal('');

  model = signal(emptyChannel());
  channelForm = form(this.model, (path) => {
    required(path.channelName, { message: 'Name is required' });
    maxLength(path.countryId, 2, { message: 'Use the 2-letter country code' });
    // The id is the primary key, so it can only be chosen when creating.
    disabled(path.channelId, () => !!this.editingId());
  });

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.load());

    this.load();
  }

  load(): void {
    this.loading.set(true);
    this.error.set('');
    this.channelService.list(this.search(), PAGE_SIZE + 1).subscribe({
      next: (channels) => {
        this.hasMore.set(channels.length > PAGE_SIZE);
        this.channels.set(channels.slice(0, PAGE_SIZE));
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(errorMessage(err, 'Failed to load channels'));
        this.loading.set(false);
      }
    });
  }

  onSearch(event: Event): void {
    this.search.set((event.target as HTMLInputElement).value);
  }

  select(channel: LiveStreamChannel): void {
    this.selected.emit(channel);
  }

  startAdd(): void {
    this.model.set(emptyChannel());
    this.channelForm().reset();
    this.showMore.set(false);
    this.formError.set('');
    this.editingId.set('');
  }

  startEdit(channel: LiveStreamChannel, event: Event): void {
    event.stopPropagation();
    this.model.set({
      channelId: channel.channelId,
      channelName: channel.channelName,
      countryId: channel.countryId ?? '',
      logoUrl: channel.logoUrl ?? '',
      channelNameAlt: channel.channelNameAlt ?? '',
      customName: channel.customName ?? '',
      city: channel.city ?? '',
      subdivision: channel.subdivision ?? '',
      launched: channel.launched ?? '',
      closed: channel.closed ?? '',
      replacedBy: channel.replacedBy ?? ''
    });
    this.channelForm().reset();
    this.showMore.set(false);
    this.formError.set('');
    this.editingId.set(channel.channelId);
  }

  cancelEdit(): void {
    this.editingId.set(null);
  }

  save(event: Event): void {
    event.preventDefault();
    if (this.channelForm().invalid()) {
      this.channelForm().markAsTouched();
      return;
    }

    const editingId = this.editingId();
    const isEdit = !!editingId;
    const value = { ...this.model() };
    value.countryId = value.countryId.toUpperCase();
    if (!isEdit && !value.channelId) {
      value.channelId = slugify(value.channelName);
    }
    if (!value.channelId) {
      this.formError.set('Channel ID is required');
      return;
    }

    this.saving.set(true);
    this.formError.set('');

    const request = isEdit
      ? this.channelService.update(editingId, value)
      : this.channelService.create(value);

    request.subscribe({
      next: (channel) => {
        this.saving.set(false);
        this.editingId.set(null);
        this.saved.emit(channel);
        this.selected.emit(channel);
        this.load();
      },
      error: (err) => {
        this.formError.set(errorMessage(err, 'Failed to save channel'));
        this.saving.set(false);
      }
    });
  }

  delete(channel: LiveStreamChannel): void {
    this.channelService.delete(channel.channelId).subscribe({
      next: () => {
        if (this.selectedId() === channel.channelId) {
          this.selected.emit(null);
        }
        if (this.editingId() === channel.channelId) {
          this.editingId.set(null);
        }
        this.load();
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to delete channel'))
    });
  }

  isClosed(channel: LiveStreamChannel): boolean {
    return Boolean(channel.closed || channel.replacedBy);
  }

  hideBrokenLogo(event: Event): void {
    (event.target as HTMLImageElement).style.visibility = 'hidden';
  }
}

function emptyChannel(): Required<LiveStreamChannel> {
  return {
    channelId: '',
    channelName: '',
    countryId: '',
    logoUrl: '',
    channelNameAlt: '',
    customName: '',
    city: '',
    subdivision: '',
    launched: '',
    closed: '',
    replacedBy: ''
  };
}

function slugify(value: string): string {
  return value
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}
