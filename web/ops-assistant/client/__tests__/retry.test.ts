import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchWithRetry, withRetry } from '../lib/retry';

describe('withRetry', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('retries transient failures and returns the eventual value', async () => {
    const operation = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(new Error('transient'))
      .mockResolvedValueOnce('ok');
    const onRetry = vi.fn();

    const promise = withRetry(operation, { retries: 2, baseDelayMs: 10, onRetry });
    await vi.runAllTimersAsync();

    await expect(promise).resolves.toBe('ok');
    expect(operation).toHaveBeenCalledTimes(2);
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('does not retry non-retryable errors', async () => {
    const operation = vi.fn<() => Promise<string>>().mockRejectedValue({
      response: { status: 400 },
    });
    const promise = withRetry(operation, { retries: 3, baseDelayMs: 10 });

    const expectation = expect(promise).rejects.toMatchObject({ response: { status: 400 } });
    await vi.runAllTimersAsync();
    await expectation;

    expect(operation).toHaveBeenCalledTimes(1);
  });

  it('gives up after exhausting retries', async () => {
    const operation = vi.fn<() => Promise<string>>().mockRejectedValue(new Error('always down'));
    const promise = withRetry(operation, { retries: 2, baseDelayMs: 5 });

    const expectation = expect(promise).rejects.toThrow('always down');
    await vi.runAllTimersAsync();
    await expectation;

    expect(operation).toHaveBeenCalledTimes(3);
  });
});

describe('fetchWithRetry', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('retries 5xx responses and returns the final successful response', async () => {
    const fetchMock = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(new Response('boom', { status: 500 }))
      .mockResolvedValueOnce(new Response('ok', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);

    const promise = fetchWithRetry('/api/test-metrics', undefined, { retries: 1, baseDelayMs: 10 });
    await vi.runAllTimersAsync();

    const response = await promise;
    expect(response.ok).toBe(true);
    await expect(response.text()).resolves.toBe('ok');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not retry 4xx responses', async () => {
    const fetchMock = vi
      .fn<typeof fetch>()
      .mockResolvedValue(new Response('bad request', { status: 400 }));
    vi.stubGlobal('fetch', fetchMock);

    const promise = fetchWithRetry('/api/agent/intent', undefined, { retries: 3, baseDelayMs: 10 });

    const expectation = expect(promise).rejects.toMatchObject({ name: 'NonRetryableError' });
    await vi.runAllTimersAsync();
    await expectation;

    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
