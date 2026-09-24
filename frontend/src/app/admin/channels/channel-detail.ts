import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterLink } from '@angular/router';

import { ChannelDetail as ChannelDetailModel } from '../models/live-stream-channel';
import { LiveStreamSource } from '../models/live-stream-source';
import { ChannelService } from '../services/channel.service';
import { SourceService } from '../services/source.service';

@Component({
  selector: 'app-channel-detail',
  imports: [CommonModule, RouterLink],
  templateUrl: './channel-detail.html',
  styleUrl: './channel-detail.scss'
})
export class ChannelDetail {
  private readonly channelService = inject(ChannelService);
  private readonly sourceService = inject(SourceService);
  private readonly route = inject(ActivatedRoute);

  channelId = this.route.snapshot.paramMap.get('channelId') ?? '';
  channel = signal<ChannelDetailModel | null>(null);
  loading = signal(true);
  error = signal('');

  constructor() {
    this.load();
  }

  load(): void {
    this.loading.set(true);
    this.error.set('');
    this.channelService.get(this.channelId).subscribe({
      next: (channel) => {
        this.channel.set(channel);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to load channel');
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

  isClosed(): boolean {
    const channel = this.channel();
    return Boolean(channel && (channel.closed || channel.replacedBy));
  }

  displayField(label: string, value?: string): { label: string; value: string } | null {
    return value ? { label, value } : null;
  }

  fields(): Array<{ label: string; value: string }> {
    const channel = this.channel();
    if (!channel) {
      return [];
    }

    const optional = [
      this.displayField('Alternative name', channel.channelNameAlt),
      this.displayField('Country', channel.countryId),
      this.displayField('City', channel.city),
      this.displayField('Subdivision', channel.subdivision),
      this.displayField('Launched', channel.launched),
      this.displayField('Closed', channel.closed),
      this.displayField('Replaced by', channel.replacedBy),
      this.displayField('Custom name', channel.customName),
      this.displayField('Logo URL', channel.logoUrl)
    ].filter((field): field is { label: string; value: string } => field !== null);

    return [{ label: 'Channel ID', value: channel.channelId }, ...optional];
  }
}
