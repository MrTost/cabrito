import { Component, ElementRef, afterRenderEffect, computed, effect, input, signal, viewChild } from '@angular/core';

const MAX_LINES = 2000;

interface LogLine {
  id: number;
  text: string;
  level: 'error' | 'normal';
}

/** Tails a server-sent-events log endpoint (a `data: <line>` stream). */
@Component({
  selector: 'app-log-panel',
  templateUrl: './log-panel.html',
  styleUrl: './log-panel.scss'
})
export class LogPanel {
  endpoint = input('/api/admin/logs');
  heading = input('Server log');

  lines = signal<LogLine[]>([]);
  connected = signal(false);
  paused = signal(false);
  filter = signal('');
  /** Lines received while paused, shown once resumed. */
  pending = signal(0);

  visibleLines = computed(() => {
    const filter = this.filter().trim().toLowerCase();
    const lines = this.lines();
    return filter ? lines.filter((line) => line.text.toLowerCase().includes(filter)) : lines;
  });

  private readonly scroller = viewChild.required<ElementRef<HTMLElement>>('scroller');
  private events?: EventSource;
  private buffer: LogLine[] = [];
  private nextId = 0;
  private flushScheduled = false;
  private stickToBottom = true;

  constructor() {
    effect((onCleanup) => {
      this.connect(this.endpoint());
      onCleanup(() => this.events?.close());
    });

    afterRenderEffect(() => {
      this.visibleLines();
      if (this.stickToBottom) {
        const element = this.scroller().nativeElement;
        element.scrollTop = element.scrollHeight;
      }
    });
  }

  onScroll(): void {
    const element = this.scroller().nativeElement;
    this.stickToBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 24;
  }

  onFilter(event: Event): void {
    this.filter.set((event.target as HTMLInputElement).value);
  }

  togglePause(): void {
    this.paused.update((paused) => !paused);
    if (!this.paused()) {
      this.stickToBottom = true;
      this.flush();
    }
  }

  clear(): void {
    this.buffer = [];
    this.lines.set([]);
    this.pending.set(0);
  }

  lineClass(line: LogLine): string {
    return line.level === 'error' ? 'line error' : 'line';
  }

  private connect(url: string): void {
    this.buffer = [];
    this.nextId = 0;
    this.lines.set([]);
    this.pending.set(0);
    this.connected.set(false);
    this.stickToBottom = true;

    const events = new EventSource(url);
    this.events = events;

    events.onopen = () => {
      // The server replays its recent history on every (re)connect.
      this.buffer = [];
      this.lines.set([]);
      this.pending.set(0);
      this.connected.set(true);
    };
    events.onerror = () => this.connected.set(false);
    events.onmessage = (event: MessageEvent<string>) => this.receive(event.data);
  }

  private receive(text: string): void {
    const level = /\b(error|fail(ed|ure)?|panic)\b/i.test(text) ? 'error' : 'normal';
    this.buffer.push({ id: this.nextId++, text, level });

    if (this.paused()) {
      this.pending.update((count) => count + 1);
      return;
    }

    // Batch bursts of lines into one render.
    if (!this.flushScheduled) {
      this.flushScheduled = true;
      requestAnimationFrame(() => this.flush());
    }
  }

  private flush(): void {
    this.flushScheduled = false;
    if (this.paused() || this.buffer.length === 0) {
      return;
    }

    const incoming = this.buffer;
    this.buffer = [];
    this.pending.set(0);
    this.lines.update((lines) => [...lines, ...incoming].slice(-MAX_LINES));
  }
}
