import { Component, inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { LiveStreamSource } from '../models/live-stream-source';
import { ChannelService } from '../services/channel.service';
import { LogPanel } from '../shared/log-panel';
import { ChannelPanel } from './channel-panel';
import { PlayerPanel } from './player-panel';
import { SourcePanel } from './source-panel';

@Component({
  selector: 'app-manage',
  imports: [ChannelPanel, SourcePanel, PlayerPanel, LogPanel],
  templateUrl: './manage.html',
  styleUrl: './manage.scss'
})
export class Manage {
  private readonly channelService = inject(ChannelService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  selectedChannel = signal<LiveStreamChannel | null>(null);
  playing = signal<LiveStreamSource | null>(null);

  constructor() {
    const channelId = this.route.snapshot.queryParamMap.get('channel');
    if (channelId) {
      this.channelService.get(channelId).subscribe({
        next: ({ sources: _sources, ...channel }) => this.selectedChannel.set(channel),
        error: () => this.select(null)
      });
    }
  }

  select(channel: LiveStreamChannel | null): void {
    const previous = this.selectedChannel();
    if (!channel && previous && this.playing()?.channelId === previous.channelId) {
      // The channel was deleted along with its sources.
      this.playing.set(null);
    }

    this.selectedChannel.set(channel);
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { channel: channel?.channelId ?? null },
      replaceUrl: true
    });
  }

  onChannelSaved(channel: LiveStreamChannel): void {
    if (this.selectedChannel()?.channelId === channel.channelId) {
      this.selectedChannel.set(channel);
    }
  }

  togglePlay(source: LiveStreamSource): void {
    this.playing.set(this.playing()?.sourceId === source.sourceId ? null : source);
  }

  onSourceRemoved(source: LiveStreamSource): void {
    if (this.playing()?.sourceId === source.sourceId) {
      this.playing.set(null);
    }
  }
}
