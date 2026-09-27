import { Component, computed, inject, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { CommonModule } from '@angular/common';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { ChannelService } from '../services/channel.service';
import { SourceService } from '../services/source.service';

// The catalog now has tens of thousands of channels (iptv-org import), so
// the picker below searches instead of loading everything into one <select>.
const CHANNEL_RESULT_LIMIT = 20;

@Component({
  selector: 'app-source-form',
  imports: [CommonModule, ReactiveFormsModule, RouterLink],
  templateUrl: './source-form.html',
  styleUrl: './source-form.scss'
})
export class SourceForm {
  private readonly fb = inject(FormBuilder);
  private readonly sourceService = inject(SourceService);
  private readonly channelService = inject(ChannelService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  sourceId = this.route.snapshot.paramMap.get('sourceId') ?? '';
  isEdit = signal(this.sourceId !== '');

  channelSearch = signal('');
  channelResults = signal<LiveStreamChannel[]>([]);
  /** The currently-assigned channel, tracked separately from the search
   * results so it doesn't vanish from the picker just because the search
   * text no longer matches it. */
  selectedChannel = signal<LiveStreamChannel | null>(null);

  /** The picker's options: the current selection pinned first (even if the
   * latest search doesn't include it), then the live search results. */
  channelOptions = computed(() => {
    const selected = this.selectedChannel();
    const results = this.channelResults();
    if (selected && !results.some((channel) => channel.channelId === selected.channelId)) {
      return [selected, ...results];
    }
    return results;
  });

  saving = signal(false);
  error = signal('');

  form = this.fb.nonNullable.group({
    channelId: [''],
    providerId: ['', [Validators.required]],
    channelName: [''],
    channelNum: [''],
    channelUrl: ['', [Validators.required]],
    sourceUrl: [''],
    sourceFile: [''],
    resolution: ['']
  });

  constructor() {
    toObservable(this.channelSearch)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.searchChannels());

    this.searchChannels();

    const prefillChannelId = this.route.snapshot.queryParamMap.get('channelId');
    if (prefillChannelId) {
      this.form.controls.channelId.setValue(prefillChannelId);
      this.loadSelectedChannel(prefillChannelId);
    }

    if (this.isEdit()) {
      this.sourceService.get(this.sourceId).subscribe({
        next: (source) => {
          this.form.patchValue({
            channelId: source.channelId ?? '',
            providerId: source.providerId,
            channelName: source.channelName ?? '',
            channelNum: source.channelNum ?? '',
            channelUrl: source.channelUrl,
            sourceUrl: source.sourceUrl ?? '',
            sourceFile: source.sourceFile ?? '',
            resolution: source.resolution ?? ''
          });
          if (source.channelId) {
            this.loadSelectedChannel(source.channelId);
          }
        },
        error: (err) => this.error.set(err?.error ?? 'Failed to load source')
      });
    }
  }

  onChannelSearch(event: Event): void {
    this.channelSearch.set((event.target as HTMLInputElement).value);
  }

  onChannelPick(event: Event): void {
    const channelId = (event.target as HTMLSelectElement).value;
    this.form.controls.channelId.setValue(channelId);

    if (!channelId) {
      this.selectedChannel.set(null);
      return;
    }

    const known = this.channelOptions().find((channel) => channel.channelId === channelId);
    this.selectedChannel.set(known ?? { channelId, channelName: channelId });
  }

  private searchChannels(): void {
    this.channelService
      .list({
        search: this.channelSearch(),
        country: '',
        category: '',
        hasSources: 'all',
        device: '',
        sort: 'name',
        dir: 'asc',
        page: 1,
        pageSize: CHANNEL_RESULT_LIMIT
      })
      .subscribe({
        next: (result) => this.channelResults.set(result.items),
        error: () => {
          // Non-fatal: the picker's search results just stay empty.
        }
      });
  }

  private loadSelectedChannel(channelId: string): void {
    this.channelService.get(channelId).subscribe({
      next: (channel) => this.selectedChannel.set(channel),
      error: () => this.selectedChannel.set({ channelId, channelName: `${channelId} (not found)` })
    });
  }

  save(): void {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }

    const value = { ...this.form.getRawValue() };
    this.saving.set(true);
    this.error.set('');

    const request = this.isEdit()
      ? this.sourceService.update(this.sourceId, { sourceId: this.sourceId, ...value })
      : this.sourceService.create({ sourceId: '', ...value });

    request.subscribe({
      next: () => {
        void this.router.navigate(['/admin/sources']);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to save source');
        this.saving.set(false);
      }
    });
  }

  cancel(): void {
    const channelId = this.form.controls.channelId.value;
    if (channelId) {
      void this.router.navigate(['/admin/channels', channelId]);
    } else {
      void this.router.navigate(['/admin/sources']);
    }
  }
}
