import { Component, inject, input, output, signal } from '@angular/core';

import { CategoryOption } from '../models/live-stream-channel';
import { LiveStreamDevice } from '../models/live-stream-device';
import { ChannelService } from '../services/channel.service';
import { DeviceService } from '../services/device.service';
import { ConfirmButton } from '../shared/confirm-button';
import { errorMessage } from '../shared/error-message';

/** Create/rename/delete devices. The parent owns the actual device list (so
 * it can share it with the channel panel too) and reloads it whenever this
 * panel reports a change. */
@Component({
  selector: 'app-device-manager-panel',
  imports: [ConfirmButton],
  templateUrl: './device-manager-panel.html',
  styleUrl: './device-manager-panel.scss'
})
export class DeviceManagerPanel {
  private readonly deviceService = inject(DeviceService);
  private readonly channelService = inject(ChannelService);

  devices = input<LiveStreamDevice[]>([]);
  selectedId = input<string | null>(null);
  selected = output<LiveStreamDevice | null>();
  changed = output<void>();

  categories = signal<CategoryOption[]>([]);

  editingDeviceId = signal<string | null>(null);
  deviceNameDraft = signal('');
  /** Category ids the device being edited auto-includes; saved together with
   * the name. */
  autoIncludeDraft = signal<Set<string>>(new Set());
  newDeviceName = signal('');
  error = signal('');

  constructor() {
    this.channelService.listCategories().subscribe({ next: (categories) => this.categories.set(categories) });
  }

  select(device: LiveStreamDevice): void {
    this.selected.emit(device);
  }

  startEdit(device: LiveStreamDevice, event: Event): void {
    event.stopPropagation();
    this.editingDeviceId.set(device.deviceId);
    this.deviceNameDraft.set(device.deviceName);
    this.autoIncludeDraft.set(new Set(device.autoIncludeCategories ?? []));
    this.error.set('');
  }

  cancelEdit(event: Event): void {
    event.stopPropagation();
    this.editingDeviceId.set(null);
  }

  toggleAutoInclude(categoryId: string): void {
    this.autoIncludeDraft.update((current) => {
      const next = new Set(current);
      if (next.has(categoryId)) {
        next.delete(categoryId);
      } else {
        next.add(categoryId);
      }
      return next;
    });
  }

  save(device: LiveStreamDevice, event: Event): void {
    event.stopPropagation();
    const deviceName = this.deviceNameDraft().trim();
    if (!deviceName) {
      return;
    }

    this.deviceService.update(device.deviceId, deviceName, [...this.autoIncludeDraft()]).subscribe({
      next: () => {
        this.editingDeviceId.set(null);
        this.changed.emit();
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to rename device'))
    });
  }

  add(event: Event): void {
    event.preventDefault();
    const deviceName = this.newDeviceName().trim();
    if (!deviceName) {
      return;
    }

    this.deviceService.create({ deviceId: '', deviceName }).subscribe({
      next: () => {
        this.newDeviceName.set('');
        this.error.set('');
        this.changed.emit();
      },
      error: (err) => this.error.set(errorMessage(err, 'Failed to create device'))
    });
  }

  delete(device: LiveStreamDevice): void {
    this.deviceService.delete(device.deviceId).subscribe({
      next: () => this.changed.emit(),
      error: (err) => this.error.set(errorMessage(err, 'Failed to delete device'))
    });
  }
}