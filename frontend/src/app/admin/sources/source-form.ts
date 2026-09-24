import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { LiveStreamChannel } from '../models/live-stream-channel';
import { ChannelService } from '../services/channel.service';
import { SourceService } from '../services/source.service';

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
  channels = signal<LiveStreamChannel[]>([]);
  // Set when the edited source references a channel missing from the list,
  // so it still appears in the dropdown and is not silently cleared on save.
  missingChannelId = signal('');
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

  private sourceLoaded = false;
  private channelsLoaded = false;
  private currentChannelId = '';

  constructor() {
    this.channelService.list('').subscribe({
      next: (channels) => {
        this.channels.set(channels);
        this.channelsLoaded = true;
        this.checkMissingChannel();
      },
      error: () => {
        // Non-fatal: the channel dropdown stays empty.
        this.channelsLoaded = true;
      }
    });

    const prefillChannelId = this.route.snapshot.queryParamMap.get('channelId');
    if (prefillChannelId) {
      this.form.controls.channelId.setValue(prefillChannelId);
    }

    if (this.isEdit()) {
      this.sourceService.get(this.sourceId).subscribe({
        next: (source) => {
          this.currentChannelId = source.channelId ?? '';
          this.sourceLoaded = true;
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
          this.checkMissingChannel();
        },
        error: (err) => this.error.set(err?.error ?? 'Failed to load source')
      });
    }
  }

  private checkMissingChannel(): void {
    if (!this.sourceLoaded || !this.channelsLoaded) {
      return;
    }

    const id = this.currentChannelId;
    if (id && !this.channels().some((channel) => channel.channelId === id)) {
      this.missingChannelId.set(id);
    } else {
      this.missingChannelId.set('');
    }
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
