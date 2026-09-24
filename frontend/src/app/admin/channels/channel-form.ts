import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { ChannelService } from '../services/channel.service';

@Component({
  selector: 'app-channel-form',
  imports: [CommonModule, ReactiveFormsModule, RouterLink],
  templateUrl: './channel-form.html',
  styleUrl: './channel-form.scss'
})
export class ChannelForm {
  private readonly fb = inject(FormBuilder);
  private readonly channelService = inject(ChannelService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  channelId = this.route.snapshot.paramMap.get('channelId') ?? '';
  isEdit = signal(this.channelId !== '');
  saving = signal(false);
  error = signal('');

  form = this.fb.nonNullable.group({
    channelId: [''],
    channelName: ['', [Validators.required]],
    channelNameAlt: [''],
    countryId: [''],
    city: [''],
    subdivision: [''],
    launched: [''],
    closed: [''],
    replacedBy: [''],
    customName: [''],
    logoUrl: ['']
  });

  constructor() {
    if (this.isEdit()) {
      this.form.controls.channelId.disable();
      this.channelService.get(this.channelId).subscribe({
        next: (channel) => {
          this.form.patchValue({
            channelId: channel.channelId,
            channelName: channel.channelName ?? '',
            channelNameAlt: channel.channelNameAlt ?? '',
            countryId: channel.countryId ?? '',
            city: channel.city ?? '',
            subdivision: channel.subdivision ?? '',
            launched: channel.launched ?? '',
            closed: channel.closed ?? '',
            replacedBy: channel.replacedBy ?? '',
            customName: channel.customName ?? '',
            logoUrl: channel.logoUrl ?? ''
          });
        },
        error: (err) => this.error.set(err?.error ?? 'Failed to load channel')
      });
    }
  }

  save(): void {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }

    const value = { ...this.form.getRawValue() };
    if (!this.isEdit() && !value.channelId) {
      value.channelId = this.slugify(value.channelName);
    }

    if (!value.channelId) {
      this.error.set('channelId is required');
      return;
    }

    this.saving.set(true);
    this.error.set('');

    const request = this.isEdit()
      ? this.channelService.update(this.channelId, value)
      : this.channelService.create(value);

    request.subscribe({
      next: () => {
        void this.router.navigate(['/admin/channels']);
      },
      error: (err) => {
        this.error.set(err?.error ?? 'Failed to save channel');
        this.saving.set(false);
      }
    });
  }

  cancel(): void {
    void this.router.navigate(['/admin/channels']);
  }

  private slugify(value: string): string {
    return value
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
  }
}
