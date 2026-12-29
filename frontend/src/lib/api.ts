export interface ApiSuccessEnvelope<T> {
  data: T;
  meta?: Record<string, unknown>;
}

export interface ApiErrorDetail {
  field?: string;
  message: string;
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
    details: ApiErrorDetail[];
  };
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: ApiErrorDetail[];

  constructor(status: number, code: string, message: string, details: ApiErrorDetail[] = []) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

interface RequestOptions extends Omit<RequestInit, 'body'> {
  timeoutMs?: number;
  body?: unknown;
}

/**
 * Lightweight API helper aligned with TableTap's JSON envelope contract.
 * Uses cookie credentials so session tokens never live in localStorage.
 */
export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { timeoutMs = 8000, body, headers, signal, ...rest } = options;
  const controller = new AbortController();
  const timeout = window.setTimeout(() => controller.abort(), timeoutMs);

  const forwardAbort = () => controller.abort();
  signal?.addEventListener('abort', forwardAbort);

  try {
    const response = await fetch(path, {
      ...rest,
      credentials: 'include',
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...headers,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });

    const payload = (await response.json().catch(() => null)) as
      ApiSuccessEnvelope<T> | ApiErrorEnvelope | null;

    if (!response.ok) {
      if (payload && 'error' in payload) {
        throw new ApiError(
          response.status,
          payload.error.code,
          payload.error.message,
          payload.error.details ?? [],
        );
      }
      throw new ApiError(response.status, 'REQUEST_FAILED', 'The request could not be completed.');
    }

    if (!payload || !('data' in payload)) {
      throw new ApiError(response.status, 'INVALID_RESPONSE', 'Received an unexpected response.');
    }

    return payload.data;
  } finally {
    window.clearTimeout(timeout);
    signal?.removeEventListener('abort', forwardAbort);
  }
}

export interface HealthReadyResponse {
  status: string;
}

export function fetchBackendReadiness(signal?: AbortSignal): Promise<HealthReadyResponse> {
  return apiRequest<HealthReadyResponse>('/health/ready', { signal });
}
