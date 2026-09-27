import { Component, inject, input, output, signal } from '@angular/core';

import { LiveStreamDevice } from '../models/live-stream-device';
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

  devices = input<LiveStreamDevice[]>([]);
  selectedId = input<string | null>(null);
  selected = output<LiveStreamDevice | null>();
  changed = output<void>();

  editingDeviceId = signal<string | null>(null);
  deviceNameDraft = signal('');
  newDeviceName = signal('');
  error = signal('');

  select(device: LiveStreamDevice): void {
    this.selected.emit(device);
  }

  startEdit(device: LiveStreamDevice, event: Event): void {
    event.stopPropagation();
    this.editingDeviceId.set(device.deviceId);
    this.deviceNameDraft.set(device.deviceName);
    this.error.set('');
  }

  cancelEdit(event: Event): void {
    event.stopPropagation();
    this.editingDeviceId.set(null);
  }

  save(device: LiveStreamDevice, event: Event): void {
    event.stopPropagation();
    const deviceName = this.deviceNameDraft().trim();
    if (!deviceName) {
      return;
    }

    this.deviceService.update(device.deviceId, deviceName).subscribe({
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
