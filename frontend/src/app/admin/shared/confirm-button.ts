import { Component, OnDestroy, input, output, signal } from '@angular/core';

/**
 * A delete-style button that asks for a second click instead of opening a
 * browser confirm dialog. It resets itself after a few seconds.
 */
@Component({
  selector: 'app-confirm-button',
  template: `
    <button
      type="button"
      class="btn btn-small btn-danger"
      [class.armed]="armed()"
      [disabled]="disabled()"
      (click)="onClick($event)"
    >
      {{ armed() ? confirmLabel() : label() }}
    </button>
  `,
  styles: `
    .armed {
      background: var(--danger);
      color: #fff;
    }
  `
})
export class ConfirmButton implements OnDestroy {
  label = input('Delete');
  confirmLabel = input('Confirm');
  disabled = input(false);
  confirmed = output<void>();

  armed = signal(false);
  private timer?: ReturnType<typeof setTimeout>;

  onClick(event: Event): void {
    event.stopPropagation();

    if (this.armed()) {
      this.reset();
      this.confirmed.emit();
      return;
    }

    this.armed.set(true);
    this.timer = setTimeout(() => this.armed.set(false), 3000);
  }

  ngOnDestroy(): void {
    clearTimeout(this.timer);
  }

  private reset(): void {
    clearTimeout(this.timer);
    this.armed.set(false);
  }
}
