import { Component, inject, signal } from '@angular/core';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { LiveStreamDevice } from '../models/live-stream-device';
import { LiveStreamSource } from '../models/live-stream-source';
import { PlayerPanel } from '../manage/player-panel';
import { DeviceService } from '../services/device.service';
import { LogPanel } from '../shared/log-panel';
import { DeviceChannelPanel } from './device-channel-panel';
import { DeviceManagerPanel } from './device-manager-panel';

@Component({
  selector: 'app-devices',
  imports: [DeviceChannelPanel, DeviceManagerPanel, PlayerPanel, LogPanel],
  templateUrl: './devices.html',
  styleUrl: './devices.scss'
})
export class Devices {
  private readonly deviceService = inject(DeviceService);

  devices = signal<LiveStreamDevice[]>([]);
  selectedDevice = signal<LiveStreamDevice | null>(null);
  playing = signal<LiveStreamSource | null>(null);

  constructor() {
    this.reloadDevices();
  }

  reloadDevices(): void {
    this.deviceService.list().subscribe({
      next: (devices) => {
        this.devices.set(devices);
        // The selected device may have just been renamed or deleted.
        const selectedId = this.selectedDevice()?.deviceId;
        if (selectedId) {
          this.selectedDevice.set(devices.find((d) => d.deviceId === selectedId) ?? null);
        }
      }
    });
  }

  selectDevice(device: LiveStreamDevice | null): void {
    this.selectedDevice.set(device);
  }

  /** Previews a channel's combined output (every one of its sources, same as
   * the exported playlist would use) rather than a single specific source. */
  togglePlay(channel: LiveStreamChannel): void {
    const current = this.playing();
    if (current?.channelId === channel.channelId) {
      this.playing.set(null);
      return;
    }

    this.playing.set({ sourceId: '', channelId: channel.channelId, providerId: '', channelUrl: '' });
  }
}
