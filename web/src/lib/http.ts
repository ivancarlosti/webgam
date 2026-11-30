// Shared HTTP plumbing: one axios instance, one error type.
//
// The SPA is served by the same Go binary that owns the API, so every request is
// same-origin and the HttpOnly session cookie travels automatically: no token is
// ever kept in JavaScript. Every failure is normalised into ApiError, whose
// `code` is the machine-readable value the server sends.
import axios, { type AxiosError, type AxiosRequestConfig } from 'axios';

interface ErrorBody {
  code?: string;
  error?: string;
  field?: string;
}

/** ApiError carries the status, the code and the optional field of a failure. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly field?: string;

  constructor(status: number, code: string, message: string, field?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.field = field;
  }
}

/** defaultCode maps a status onto the code the server would have sent. */
function defaultCode(status: number): string {
  switch (status) {
    case 400:
      return 'validation_error';
    case 401:
      return 'unauthorized';
    case 403:
      return 'forbidden';
    case 404:
      return 'not_found';
    case 409:
      return 'conflict';
    case 429:
      return 'too_many_runs';
    case 500:
    case 502:
    case 503:
      return 'internal_error';
    default:
      return status >= 500 ? 'internal_error' : 'validation_error';
  }
}

export const client = axios.create({
  // Relative base URL: the SPA talks to whatever origin served it.
  baseURL: '/api',
  // An update download or a long command may take minutes.
  timeout: 600_000,
  headers: { Accept: 'application/json' },
});

/** onUnauthorized is called when the session expired, wired to the router. */
let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: () => void): void {
  unauthorizedHandler = handler;
}

/** request performs one call and converts any failure into an ApiError. */
export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  try {
    const response = await client.request<T>(config);
    return response.data;
  } catch (error) {
    const failure = error as AxiosError<ErrorBody>;
    const status = failure.response?.status ?? 0;
    const body = failure.response?.data ?? {};
    const code = body.code ?? (status === 0 ? 'network' : defaultCode(status));
    const message = body.error ?? failure.message ?? 'unknown error';
    if (status === 401 && unauthorizedHandler) {
      unauthorizedHandler();
    }
    throw new ApiError(status, code, message, body.field);
  }
}

/** messageOf renders any thrown value as a string for the UI. */
export function messageOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}

/** codeOf renders the machine-readable code of any thrown value. */
export function codeOf(error: unknown): string {
  return error instanceof ApiError ? error.code : 'internal_error';
}
