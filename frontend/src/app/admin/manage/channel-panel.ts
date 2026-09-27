import { Component, computed, inject, input, output, signal } from '@angular/core';
import { toObservable } from '@angular/core/rxjs-interop';
import { FormField, disabled, form, maxLength, required } from '@angular/forms/signals';
import { debounceTime, distinctUntilChanged, skip } from 'rxjs';

import {
  CategoryOption,
  ChannelSort,
  CountryOption,
  HasSourcesFilter,
  LiveStreamChannel,
  SortDir
} from '../models/live-stream-channel';
import { ChannelService } from '../services/channel.service';
import { ConfirmButton } from '../shared/confirm-button';
import { errorMessage } from '../shared/error-message';

const PAGE_SIZE = 50;
/** Start loading the next page once the scroller has this many px left. */
const SCROLL_THRESHOLD_PX = 200;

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
  total = signal(0);
  countries = signal<CountryOption[]>([]);
  categories = signal<CategoryOption[]>([]);

  search = signal('');
  country = signal('');
  category = signal('');
  hasSources = signal<HasSourcesFilter>('all');
  sort = signal<ChannelSort>('name');
  dir = signal<SortDir>('asc');
  page = signal(1);

  loading = signal(false);
  loadingMore = signal(false);
  error = signal('');

  hasMore = computed(() => this.channels().length < this.total());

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
      device: '',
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
      replacedBy: channel.replacedBy ?? '',
      deviceIds: channel.deviceIds ?? []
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
        this.reset();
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
        this.reset();
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to delete channel'))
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
    replacedBy: '',
    deviceIds: []
  };
}

function slugify(value: string): string {
  return value
    .toLowerCase()
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}
