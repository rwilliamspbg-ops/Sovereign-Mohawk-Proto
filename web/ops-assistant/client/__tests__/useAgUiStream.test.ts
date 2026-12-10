// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, renderHook } from '@testing-library/react';
import { useAgUiStream } from '../hooks/useAgUiStream';
import type { AgUiEvent, A2UiEnvelope } from '../types/protocol';

class MockEventSource {
  static instances: MockEventSource[] = [];

  readonly url: string;
  readyState = 0;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  private listeners = new Map<string, Set<(event: MessageEvent) => void>>();

  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (event: MessageEvent) => void): void {
    const listeners = this.listeners.get(type) ?? new Set();
    listeners.add(listener);
    this.listeners.set(type, listeners);
  }

  close(): void {
    this.readyState = 3;
  }

  open(): void {
    this.readyState = 1;
    this.onopen?.();
  }

  fail(): void {
    this.onerror?.();
  }

  emit(type: 'ag-ui', data: unknown): void {
    const message = { data: JSON.stringify(data) } as MessageEvent;
    for (const listener of this.listeners.get(type) ?? []) listener(message);
  }
}

const envelope: A2UiEnvelope = {
  version: '1.0',
  surface: 'main',
  workflow: 'alert-triage',
  role: 'operator',
  layout: {
    type: 'stack',
    components: [
      { id: 'title', kind: 'text', props: { title: 'Agent Surface', body: 'Stream is live.' } },
    ],
  },
  actions: [],
};

function makeEvent(sequence: number): AgUiEvent {
  return {
    version: '1.0',
    eventId: `evt-${sequence}`,
    timestamp: new Date().toISOString(),
    sequence,
    kind: 'agent.ui.replace',
    payload: { envelope },
  };
}

describe('useAgUiStream', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    MockEventSource.instances = [];
    vi.stubGlobal('EventSource', MockEventSource);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('opens the stream, appends events and exposes the latest envelope', () => {
    const { result } = renderHook(() =>
      useAgUiStream({ workflow: 'alert-triage', role: 'operator' })
    );

    expect(result.current.connectionStatus).toBe('connecting');
    const source = MockEventSource.instances[0];
    expect(source.url).toContain('/api/agent/events');
    expect(source.url).toContain('workflow=alert-triage');
    expect(source.url).toContain('role=operator');

    act(() => source.open());
    expect(result.current.connectionStatus).toBe('open');

    act(() => source.emit('ag-ui', makeEvent(1)));
    act(() => source.emit('ag-ui', makeEvent(2)));

    expect(result.current.events).toHaveLength(2);
    expect(result.current.latestEnvelope?.workflow).toBe('alert-triage');
    expect(result.current.lastError).toBeNull();
  });

  it('resumes with Last-Event-ID after a reconnect and dedupes replayed events', () => {
    const { result } = renderHook(() =>
      useAgUiStream({ workflow: 'metric-drilldown', role: 'operator' })
    );

    const first = MockEventSource.instances[0];
    act(() => first.open());
    act(() => first.emit('ag-ui', makeEvent(1)));
    act(() => first.emit('ag-ui', makeEvent(2)));
    expect(result.current.events).toHaveLength(2);

    act(() => first.fail());
    expect(result.current.connectionStatus).toBe('reconnecting');
    act(() => vi.advanceTimersByTime(1000));

    const second = MockEventSource.instances[1];
    expect(second.url).toContain('lastEventId=2');

    act(() => second.open());
    act(() => second.emit('ag-ui', makeEvent(2)));
    act(() => second.emit('ag-ui', makeEvent(3)));

    expect(result.current.events).toHaveLength(3);
    expect(result.current.events.filter((item) => item.sequence === 2)).toHaveLength(1);
    expect(result.current.latestEnvelope).not.toBeNull();
  });

  it('reports an invalid envelope through surfaceError', () => {
    const { result } = renderHook(() => useAgUiStream());

    const source = MockEventSource.instances[0];
    act(() => source.open());
    act(() =>
      source.emit('ag-ui', {
        ...makeEvent(1),
        payload: { envelope: { version: '1.0' } },
      })
    );

    expect(result.current.surfaceError).toContain('invalid A2UI envelope');
    expect(result.current.latestEnvelope).toBeNull();
    expect(result.current.events).toHaveLength(1);
  });

  it('replays the latest surface and appends intent events', () => {
    const { result } = renderHook(() => useAgUiStream());

    const source = MockEventSource.instances[0];
    act(() => source.open());
    act(() => source.emit('ag-ui', makeEvent(1)));
    expect(result.current.events).toHaveLength(1);

    act(() => result.current.replayLatest());
    expect(result.current.events).toHaveLength(2);
    expect(result.current.latestEnvelope).not.toBeNull();

    act(() => result.current.appendEvents([makeEvent(2)]));
    expect(result.current.events).toHaveLength(3);
    expect(result.current.latestEnvelope).not.toBeNull();
  });
});
