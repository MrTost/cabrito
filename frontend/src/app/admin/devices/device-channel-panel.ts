import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { debounceTime, distinctUntilChanged, forkJoin, skip } from 'rxjs';

import {
  CategoryOption,
  ChannelSort,
  CountryOption,
  HasSourcesFilter,
  LiveStreamChannel,
  SortDir
} from '../models/live-stream-channel';
import { LiveStreamDevice } from '../models/live-stream-device';
import { ChannelService } from '../services/channel.service';
import { errorMessage } from '../shared/error-message';

const PAGE_SIZE = 50;
/** Start loading the next page once the scroller has this many px left. */
const SCROLL_THRESHOLD_PX = 200;

/** Browses the channel catalog and marks which ones should be assigned to
 * the selected device via a checkbox per row; nothing is sent to the server
 * until Save. Channel CRUD itself lives on the Manage page — this panel only
 * ever touches the channel<->device link. */
@Component({
  selector: 'app-device-channel-panel',
  templateUrl: './device-channel-panel.html',
  styleUrl: './device-channel-panel.scss'
})
export class DeviceChannelPanel {
  private readonly channelService = inject(ChannelService);

  device = input<LiveStreamDevice | null>(null);
  playingChannelId = input<string | null>(null);
  play = output<LiveStreamChannel>();

  channels = signal<LiveStreamChannel[]>([]);
  total = signal(0);
  countries = signal<CountryOption[]>([]);
  categories = signal<CategoryOption[]>([]);

  search = signal('');
  country = signal('');
  category = signal('');
  hasSources = signal<HasSourcesFilter>('with');
  sort = signal<ChannelSort>('name');
  dir = signal<SortDir>('asc');
  page = signal(1);

  /** When true, browses channels NOT assigned to the device (candidates to
   * add) instead of its current roster. */
  showUnassigned = signal(false);

  /** Channels marked (but not yet saved) to add/remove from the device.
   * Cleared on save, on discard, or when the selected device changes. */
  pendingAdd = signal<Set<string>>(new Set());
  pendingRemove = signal<Set<string>>(new Set());
  hasPendingChanges = computed(() => this.pendingAdd().size > 0 || this.pendingRemove().size > 0);

  loading = signal(false);
  loadingMore = signal(false);
  saving = signal(false);
  error = signal('');

  hasMore = computed(() => this.channels().length < this.total());

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.reset());

    this.channelService.listCountries().subscribe({ next: (countries) => this.countries.set(countries) });
    this.channelService.listCategories().subscribe({ next: (categories) => this.categories.set(categories) });

    effect(() => {
      const device = this.device();
      untracked(() => {
        this.showUnassigned.set(false);
        this.pendingAdd.set(new Set());
        this.pendingRemove.set(new Set());
        this.channels.set([]);
        this.total.set(0);
        this.error.set('');
        if (device) {
          this.reset();
        }
      });
    });
  }

  private currentFilters() {
    const device = this.device();
    return {
      search: this.search(),
      country: this.country(),
      category: this.category(),
      hasSources: this.hasSources(),
      device: device?.deviceId ?? '',
      deviceMode: this.showUnassigned() ? ('unassigned' as const) : ('assigned' as const),
      sort: this.sort(),
      dir: this.dir()
    };
  }

  /** Reloads from page 1, replacing the list — call whenever a filter,
   * search term, the unassigned toggle, or the selected device changes. */
  reset(): void {
    if (!this.device()) {
      return;
    }

    this.page.set(1);
    this.loading.set(true);
    this.error.set('');
    this.channelService.list({ ...this.currentFilters(), page: 1, pageSize: PAGE_SIZE }).subscribe({
      next: (result) => {
        this.channels.set(result.items);
        this.total.set(result.total);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(errorMessage(err, 'Failed to load channels'));
        this.loading.set(false);
      }
    });
  }

  /** Appends the next page. Called when the list is scrolled near the bottom. */
  loadMore(): void {
    if (!this.device() || this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }

    const nextPage = this.page() + 1;
    this.loadingMore.set(true);
    this.channelService.list({ ...this.currentFilters(), page: nextPage, pageSize: PAGE_SIZE }).subscribe({
      next: (result) => {
        this.channels.update((channels) => [...channels, ...result.items]);
        this.total.set(result.total);
        this.page.set(nextPage);
        this.loadingMore.set(false);
      },
      error: (err) => {
        this.error.set(errorMessage(err, 'Failed to load more channels'));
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

  onSearch(event: Event): void {
    this.search.set((event.target as HTMLInputElement).value);
  }

  onCountryChange(event: Event): void {
    this.country.set((event.target as HTMLSelectElement).value);
    this.reset();
  }

  onCategoryChange(event: Event): void {
    this.category.set((event.target as HTMLSelectElement).value);
    this.reset();
  }

  onHasSourcesChange(event: Event): void {
    this.hasSources.set((event.target as HTMLSelectElement).value as HasSourcesFilter);
    this.reset();
  }

  onSortChange(event: Event): void {
    this.sort.set((event.target as HTMLSelectElement).value as ChannelSort);
    this.reset();
  }

  toggleDir(): void {
    this.dir.set(this.dir() === 'asc' ? 'desc' : 'asc');
    this.reset();
  }

  toggleUnassigned(): void {
    this.showUnassigned.update((value) => !value);
    this.reset();
  }

  /** Whether `channel` should show as checked right now, folding in any
   * not-yet-saved change. */
  isChecked(channel: LiveStreamChannel): boolean {
    if (this.pendingRemove().has(channel.channelId)) {
      return false;
    }
    if (this.pendingAdd().has(channel.channelId)) {
      return true;
    }
    const deviceId = this.device()?.deviceId;
    return !!deviceId && (channel.deviceIds ?? []).includes(deviceId);
  }

  /** Marks `channel` to be added/removed on the next Save — nothing is sent
   * to the server yet. */
  toggleChannel(channel: LiveStreamChannel, event: Event): void {
    event.stopPropagation();
    const deviceId = this.device()?.deviceId;
    if (!deviceId) {
      return;
    }

    const checked = (event.target as HTMLInputElement).checked;
    const wasAssigned = (channel.deviceIds ?? []).includes(deviceId);

    this.pendingAdd.update((set) => {
      const next = new Set(set);
      if (checked && !wasAssigned) {
        next.add(channel.channelId);
      } else {
        next.delete(channel.channelId);
      }
      return next;
    });
    this.pendingRemove.update((set) => {
      const next = new Set(set);
      if (!checked && wasAssigned) {
        next.add(channel.channelId);
      } else {
        next.delete(channel.channelId);
      }
      return next;
    });
  }

  /** Sends every pending add/remove to the server in one batch, then
   * reloads the current view. */
  save(): void {
    const deviceId = this.device()?.deviceId;
    if (!deviceId || this.saving() || !this.hasPendingChanges()) {
      return;
    }

    const adds = [...this.pendingAdd()];
    const removes = [...this.pendingRemove()];

    this.saving.set(true);
    this.error.set('');

    forkJoin([
      ...adds.map((channelId) => this.channelService.addDevice(channelId, deviceId)),
      ...removes.map((channelId) => this.channelService.removeDevice(channelId, deviceId))
    ]).subscribe({
      next: () => {
        this.pendingAdd.set(new Set());
        this.pendingRemove.set(new Set());
        this.saving.set(false);
        this.reset();
      },
      error: (err) => {
        this.error.set(errorMessage(err, 'Failed to save device assignment'));
        this.saving.set(false);
      }
    });
  }

  discard(): void {
    this.pendingAdd.set(new Set());
    this.pendingRemove.set(new Set());
  }

  isClosed(channel: LiveStreamChannel): boolean {
    return Boolean(channel.closed || channel.replacedBy);
  }

  /** Prefers an explicit logoUrl, then falls back to the locally-cached
   * iptv-org logo path (same convention the public playlist export uses),
   * letting the browser's own 404 handling hide it via (error) if it
   * doesn't actually exist. */
  resolveLogo(channel: LiveStreamChannel): string | null {
    if (channel.logoUrl) {
      return channel.logoUrl;
    }
    if (channel.countryId && channel.channelId) {
      return `/data/live/channel-logo/${channel.countryId}/${channel.channelId}.png`;
    }
    return null;
  }

  hideBrokenLogo(event: Event): void {
    (event.target as HTMLImageElement).style.visibility = 'hidden';
  }
}
