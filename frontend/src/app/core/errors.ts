import { HttpErrorResponse } from '@angular/common/http';
import { ApiErrorBody } from './models';

/** Normalized error for the UI. */
export interface UiError {
  status: number;
  code: string;
  message: string;
  fields: Record<string, string>;
}

function isApiError(body: unknown): body is ApiErrorBody {
  return (
    typeof body === 'object' &&
    body !== null &&
    'error' in body &&
    typeof (body as ApiErrorBody).error?.message === 'string'
  );
}

/** Turns any thrown value into a message a person can act on. */
export function toUiError(err: unknown): UiError {
  if (err instanceof HttpErrorResponse) {
    if (isApiError(err.error)) {
      const e = err.error.error;
      return {
        status: err.status,
        code: e.code,
        message: capitalize(e.message),
        fields: e.fields ?? {},
      };
    }
    if (err.status === 0) {
      return {
        status: 0,
        code: 'network',
        message: "Impossible de joindre l'API DeployHub. Vérifiez qu'elle tourne, puis réessayez.",
        fields: {},
      };
    }
    return {
      status: err.status,
      code: 'http',
      message: `L'API a répondu ${err.status}. Réessayez dans un instant.`,
      fields: {},
    };
  }
  const message = err instanceof Error ? err.message : String(err);
  return { status: -1, code: 'unknown', message: capitalize(message), fields: {} };
}

function capitalize(s: string): string {
  return s ? s[0].toUpperCase() + s.slice(1) : s;
}
