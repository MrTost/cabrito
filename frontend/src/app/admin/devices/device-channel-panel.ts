import { Component, computed, inject, input, output, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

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

/** Browses the channel catalog and assigns/unassigns channels to whichever
 * device is currently picked, via a checkbox per row. Channel CRUD itself
 * lives on the Manage page — this panel is read-only about the channel
 * details, only touching the channel<->device link. */
@Component({
  selector: 'app-device-channel-panel',
  templateUrl: './device-channel-panel.html',
  styleUrl: './device-channel-panel.scss'
})
export class DeviceChannelPanel {
  private readonly channelService = inject(ChannelService);

  devices = input<LiveStreamDevice[]>([]);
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

  /** Which device the per-row checkboxes assign channels to; '' hides the
   * checkbox column until one is picked. */
  deviceContext = signal('');
  /** When true, narrows the list to only channels already assigned to the
   * current device context, for reviewing an existing roster. */
  deviceOnly = signal(false);

  loading = signal(false);
  loadingMore = signal(false);
  error = signal('');

  hasMore = computed(() => this.channels().length < this.total());

  constructor() {
    toObservable(this.search)
      .pipe(skip(1), debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.reset());

    this.channelService.listCountries().subscribe({ next: (countries) => this.countries.set(countries) });
    this.channelService.listCategories().subscribe({ next: (categories) => this.categories.set(categories) });

    this.reset();
  }

  private currentFilters() {
    return {
      search: this.search(),
      country: this.country(),
      category: this.category(),
      hasSources: this.hasSources(),
      device: this.deviceOnly() ? this.deviceContext() : '',
      sort: this.sort(),
      dir: this.dir()
    };
  }

  /** Reloads from page 1, replacing the list — call whenever a filter,
   * search term or sort changes. */
  reset(): void {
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
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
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

  onDeviceContextChange(event: Event): void {
    this.deviceContext.set((event.target as HTMLSelectElement).value);
    this.deviceOnly.set(false);
    this.reset();
  }

  toggleDeviceOnly(): void {
    this.deviceOnly.update((value) => !value);
    this.reset();
  }

  isInDeviceContext(channel: LiveStreamChannel): boolean {
    const deviceId = this.deviceContext();
    return !!deviceId && (channel.deviceIds ?? []).includes(deviceId);
  }

  /** Adds or removes `channel` from the current device context. Only called
   * while a device context is selected, so the checkbox is visible. */
  toggleChannelDevice(channel: LiveStreamChannel, event: Event): void {
    event.stopPropagation();
    const deviceId = this.deviceContext();
    const checked = (event.target as HTMLInputElement).checked;

    const request = checked
      ? this.channelService.addDevice(channel.channelId, deviceId)
      : this.channelService.removeDevice(channel.channelId, deviceId);

    request.subscribe({
      next: () => {
        this.channels.update((channels) =>
          channels.map((c) => {
            if (c.channelId !== channel.channelId) {
              return c;
            }
            const deviceIds = checked
              ? [...(c.deviceIds ?? []), deviceId]
              : (c.deviceIds ?? []).filter((id) => id !== deviceId);
            return { ...c, deviceIds };
          })
        );
        if (this.deviceOnly() && !checked) {
          this.reset();
        }
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to update device assignment'))
    });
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
