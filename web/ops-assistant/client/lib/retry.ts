export interface RetryOptions {
  retries?: number;
  baseDelayMs?: number;
  maxDelayMs?: number;
  onRetry?: (attempt: number, error: unknown) => void;
}

class RetryableError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'RetryableError';
  }
}

class NonRetryableError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'NonRetryableError';
  }
}

function isRetryable(error: unknown): boolean {
  if (error instanceof NonRetryableError) {
    return false;
  }
  if (error instanceof RetryableError) {
    return true;
  }

  const status = (error as { response?: { status?: number } })?.response?.status;
  if (typeof status === 'number') {
    return status === 429 || status >= 500;
  }

  return true;
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export async function withRetry<T>(
  operation: () => Promise<T>,
  options: RetryOptions = {}
): Promise<T> {
  const { retries = 2, baseDelayMs = 250, maxDelayMs = 5000, onRetry } = options;

  let lastError: unknown;

  for (let attempt = 0; attempt <= retries; attempt += 1) {
    try {
      return await operation();
    } catch (error) {
      lastError = error;
      if (attempt === retries || !isRetryable(error)) {
        break;
      }

      const backoff = Math.min(maxDelayMs, baseDelayMs * 2 ** attempt);
      const jitter = Math.floor(Math.random() * Math.min(100, backoff + 1));
      onRetry?.(attempt + 1, error);
      await delay(backoff + jitter);
    }
  }

  throw lastError;
}

export async function fetchWithRetry(
  input: RequestInfo | URL,
  init?: RequestInit,
  options?: RetryOptions
): Promise<Response> {
  return withRetry(async () => {
    const response = await fetch(input, init);
    if (!response.ok) {
      throw response.status >= 500 || response.status === 429
        ? new RetryableError(`Request failed with status ${response.status}`)
        : new NonRetryableError(`Request failed with status ${response.status}`);
    }
    return response;
  }, options);
}
