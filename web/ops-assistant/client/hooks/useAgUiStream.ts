import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { buildApiUrl } from '../config';
import { isAgUiEvent } from '../lib/agui';
import { isA2UiEnvelope } from '../lib/a2ui';
import type { AgUiEvent, AgentRole, AgentWorkflow } from '../types/protocol';

export type ConnectionStatus = 'connecting' | 'open' | 'reconnecting' | 'closed';

export interface UseAgUiStreamOptions {
  workflow?: AgentWorkflow;
  role?: AgentRole;
  sessionId?: string;
}

const MAX_RETRY_ATTEMPTS = 8;
const BASE_RETRY_DELAY_MS = 1000;
const MAX_RETRY_DELAY_MS = 30000;
const MAX_EVENTS = 500;

function createSessionId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `sess_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

function withLastEventId(baseUrl: string, lastSequence: number): string {
  if (lastSequence <= 0) return baseUrl;
  const url = new URL(baseUrl, window.location.href);
  url.searchParams.set('lastEventId', String(lastSequence));
  return url.toString();
}

export function useAgUiStream(options: UseAgUiStreamOptions = {}) {
  const { workflow = 'alert-triage', role = 'operator' } = options;
  const [sessionId] = useState<string>(() => options.sessionId ?? createSessionId());
  const [events, setEvents] = useState<AgUiEvent[]>([]);
  const [connectionStatus, setConnectionStatus] = useState<ConnectionStatus>('connecting');
  const [retryCount, setRetryCount] = useState(0);
  const [lastError, setLastError] = useState<string | null>(null);
  const [surfaceError, setSurfaceError] = useState<string | null>(null);
  const [reconnectKey, setReconnectKey] = useState(0);

  const sourceRef = useRef<EventSource | null>(null);
  const lastSseSequenceRef = useRef(0);
  const seenEventIdsRef = useRef(new Set<string>());
  const retryAttemptsRef = useRef(0);

  const baseUrl = useMemo(() => {
    const url = new URL(buildApiUrl('/api/agent/events'), window.location.href);
    url.searchParams.set('sessionId', sessionId);
    url.searchParams.set('workflow', workflow);
    url.searchParams.set('role', role);
    return url.toString();
  }, [sessionId, workflow, role]);

  const appendEvents = useCallback((incoming: AgUiEvent[], trackSequence = false) => {
    const fresh: AgUiEvent[] = [];

    for (const event of incoming) {
      if (seenEventIdsRef.current.has(event.eventId)) continue;
      seenEventIdsRef.current.add(event.eventId);

      if (
        (event.kind === 'agent.ui.replace' || event.kind === 'agent.ui.patch') &&
        'envelope' in event.payload
      ) {
        if (isA2UiEnvelope(event.payload.envelope)) {
          setSurfaceError(null);
        } else {
          setSurfaceError('The agent sent an invalid A2UI envelope. Showing the fallback surface.');
        }
      }

      if (trackSequence && typeof event.sequence === 'number') {
        lastSseSequenceRef.current = Math.max(lastSseSequenceRef.current, event.sequence);
      }

      fresh.push(event);
    }

    if (fresh.length === 0) return;
    setEvents((current) => [...current, ...fresh].slice(-MAX_EVENTS));
  }, []);

  const latestEnvelope = useMemo(() => {
    for (let index = events.length - 1; index >= 0; index -= 1) {
      const event = events[index];
      if (
        (event.kind === 'agent.ui.replace' || event.kind === 'agent.ui.patch') &&
        'envelope' in event.payload &&
        isA2UiEnvelope(event.payload.envelope)
      ) {
        return event.payload.envelope;
      }
    }
    return null;
  }, [events]);

  const replayLatest = useCallback(() => {
    if (!latestEnvelope) return;
    appendEvents(
      [
        {
          version: '1.0',
          eventId: `replay_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`,
          timestamp: new Date().toISOString(),
          sessionId,
          kind: 'agent.ui.replace',
          payload: { envelope: latestEnvelope },
        },
      ],
      false
    );
  }, [appendEvents, latestEnvelope, sessionId]);

  useEffect(() => {
    let disposed = false;
    let retryTimer: number | null = null;

    const closeSource = () => {
      sourceRef.current?.close();
      sourceRef.current = null;
    };

    function scheduleRetry() {
      if (disposed) return;
      retryAttemptsRef.current += 1;
      setRetryCount(retryAttemptsRef.current);
      setLastError('Connection lost. Retrying...');

      if (retryAttemptsRef.current > MAX_RETRY_ATTEMPTS) {
        setConnectionStatus('closed');
        setLastError('Connection lost and retry limit reached. Use Reconnect to try again.');
        return;
      }

      setConnectionStatus('reconnecting');
      const backoff = Math.min(
        MAX_RETRY_DELAY_MS,
        BASE_RETRY_DELAY_MS * 2 ** (retryAttemptsRef.current - 1)
      );
      retryTimer = window.setTimeout(open, backoff);
    }

    function open() {
      if (disposed) return;
      closeSource();

      const source = new EventSource(withLastEventId(baseUrl, lastSseSequenceRef.current));
      sourceRef.current = source;
      setConnectionStatus('connecting');

      source.addEventListener('ag-ui', (message) => {
        if (disposed) return;
        try {
          const parsed = JSON.parse((message as MessageEvent).data) as unknown;
          if (!isAgUiEvent(parsed)) {
            setLastError('Received an invalid AG-UI event.');
            return;
          }
          appendEvents([parsed], true);
        } catch {
          setLastError('Received a malformed AG-UI event.');
        }
      });

      source.onopen = () => {
        if (disposed) return;
        retryAttemptsRef.current = 0;
        setRetryCount(0);
        setLastError(null);
        setConnectionStatus('open');
      };

      source.onerror = () => {
        if (disposed) return;
        closeSource();
        scheduleRetry();
      };
    }

    open();

    return () => {
      disposed = true;
      if (retryTimer !== null) {
        window.clearTimeout(retryTimer);
        retryTimer = null;
      }
      closeSource();
    };
  }, [appendEvents, baseUrl, reconnectKey]);

  const reconnect = useCallback(() => {
    retryAttemptsRef.current = 0;
    setRetryCount(0);
    setLastError(null);
    setReconnectKey((current) => current + 1);
  }, []);

  return {
    events,
    latestEnvelope,
    connectionStatus,
    retryCount,
    lastError,
    surfaceError,
    sessionId,
    appendEvents,
    replayLatest,
    reconnect,
  };
}
