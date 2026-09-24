import { Component, ElementRef, OnDestroy, computed, effect, input, output, signal, viewChild } from '@angular/core';
import Hls, { ErrorData } from 'hls.js';

import { LiveStreamSource } from '../models/live-stream-source';

type PlayerStatus = 'idle' | 'loading' | 'playing' | 'error';

@Component({
  selector: 'app-player-panel',
  templateUrl: './player-panel.html',
  styleUrl: './player-panel.scss'
})
export class PlayerPanel implements OnDestroy {
  source = input<LiveStreamSource | null>(null);
  stop = output<void>();

  status = signal<PlayerStatus>('idle');
  message = signal('');
  renditions = signal('');

  private readonly video = viewChild.required<ElementRef<HTMLVideoElement>>('video');
  private hls?: Hls;
  private recoveredMediaError = false;

  /** Played through the backend proxy, the same way IPTV clients get it. */
  streamUrl = computed(() => {
    const source = this.source();
    if (!source) {
      return '';
    }

    const channelId = encodeURIComponent(source.channelId || '_');
    return `/api/live/stream/${channelId}/index.m3u8?sourceId=${encodeURIComponent(source.sourceId)}`;
  });

  constructor() {
    effect(() => {
      const url = this.streamUrl();
      const video = this.video().nativeElement;
      this.load(video, url);
    });
  }

  ngOnDestroy(): void {
    this.teardown(this.video().nativeElement);
  }

  private load(video: HTMLVideoElement, url: string): void {
    this.teardown(video);
    this.renditions.set('');
    this.message.set('');
    this.recoveredMediaError = false;

    if (!url) {
      this.status.set('idle');
      return;
    }

    this.status.set('loading');

    if (Hls.isSupported()) {
      const hls = new Hls({ lowLatencyMode: false });
      this.hls = hls;

      hls.on(Hls.Events.MANIFEST_PARSED, (_event, data) => {
        const heights = [...new Set(data.levels.map((level) => level.height).filter(Boolean))].sort((a, b) => b - a);
        this.renditions.set(heights.map((height) => `${height}p`).join(' · '));
        this.play(video);
      });
      hls.on(Hls.Events.ERROR, (_event, data) => this.onHlsError(hls, data));

      hls.loadSource(url);
      hls.attachMedia(video);
    } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
      video.src = url;
      this.play(video);
    } else {
      this.fail('This browser cannot play HLS streams.');
    }
  }

  private play(video: HTMLVideoElement): void {
    video.play().catch(() => {
      // Autoplay with sound can be blocked; retry muted so the preview still starts.
      video.muted = true;
      video.play().catch(() => this.status.set('idle'));
    });
  }

  private onHlsError(hls: Hls, data: ErrorData): void {
    if (!data.fatal) {
      return;
    }

    if (data.type === Hls.ErrorTypes.MEDIA_ERROR && !this.recoveredMediaError) {
      this.recoveredMediaError = true;
      hls.recoverMediaError();
      return;
    }

    const httpCode = data.response?.code ? ` (HTTP ${data.response.code})` : '';
    this.fail(`Stream failed: ${data.details}${httpCode}. Check the log below for the backend's side.`);
    hls.destroy();
    this.hls = undefined;
  }

  private fail(message: string): void {
    this.status.set('error');
    this.message.set(message);
  }

  private teardown(video: HTMLVideoElement): void {
    this.hls?.destroy();
    this.hls = undefined;
    video.pause();
    video.removeAttribute('src');
    video.load();
  }

  onPlaying(): void {
    if (this.source()) {
      this.status.set('playing');
    }
  }

  onWaiting(): void {
    if (this.status() === 'playing') {
      this.status.set('loading');
    }
  }

  onVideoError(): void {
    // hls.js reports its own errors; this covers native (Safari) playback.
    if (!this.hls && this.source()) {
      this.fail('Stream failed to load. Check the log below for the backend\'s side.');
    }
  }
}
