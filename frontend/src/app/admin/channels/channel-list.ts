import { Component, inject, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { ChannelService } from '../services/channel.service';

@Component({
  selector: 'app-channel-list',
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './channel-list.html',
  styleUrl: './channel-list.scss'
})
export class ChannelList {
  private readonly channelService = inject(ChannelService);

  channels = signal<LiveStreamChannel[]>([]);
  search = signal('');
  loading = signal(false);
  error = signal('');

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.load());

    this.load();
  }

  load(): void {
    this.loading.set(true);
    this.error.set('');
    this.channelService.list(this.search()).subscribe({
      next: (channels) => {
        this.channels.set(channels);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to load channels');
        this.loading.set(false);
      }
    });
  }

  deleteChannel(channel: LiveStreamChannel): void {
    const message = `Delete channel "${channel.channelName}" and all of its sources?`;
    if (!window.confirm(message)) {
      return;
    }

    this.channelService.delete(channel.channelId).subscribe({
      next: () => this.load(),
      error: (err) => this.error.set(err?.error ?? 'Failed to delete channel')
    });
  }

  isClosed(channel: LiveStreamChannel): boolean {
    return Boolean(channel.closed || channel.replacedBy);
  }
}
