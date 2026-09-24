import { HttpErrorResponse } from '@angular/common/http';

/** Turns an HttpClient error into text for the UI; the backend replies with plain-text errors. */
export function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse) {
    if (err.status === 0) {
      return 'Cannot reach the server';
    }
    if (typeof err.error === 'string' && err.error.trim()) {
      return err.error.trim();
    }
  }

  return fallback;
}
