import { beforeEach, describe, expect, it } from 'vitest';
import type { AgUiEvent } from '../protocol/types.js';
import {
  appendAgentEvent,
  getLastSequence,
  replayAgentEvents,
  resetAgentEventLog,
} from '../agent-event-log.js';
import { buildInitialAgentEvents } from '../agent-surfaces.js';

describe('agent event log', () => {
  beforeEach(() => {
    resetAgentEventLog();
  });

  it('assigns monotonic sequences and replays from a cursor', () => {
    const events = buildInitialAgentEvents({
      workflow: 'alert-triage',
      role: 'operator',
      sessionId: 'log-test',
    });
    const appended = events.map((event) => appendAgentEvent('log-test', event));

    expect(appended.map((event) => event.sequence)).toEqual([1, 2, 3, 4, 5, 6]);
    expect(replayAgentEvents('log-test', 4).map((event) => event.sequence)).toEqual([5, 6]);
    expect(replayAgentEvents('log-test', 6)).toEqual([]);
    expect(replayAgentEvents('log-test', 0)).toHaveLength(6);
    expect(getLastSequence('log-test')).toBe(6);
  });

  it('rejects invalid events before appending them', () => {
    const base = buildInitialAgentEvents({
      workflow: 'alert-triage',
      role: 'viewer',
      sessionId: 'invalid-test',
    })[0];
    const invalid = { ...base, timestamp: 'not-a-timestamp' } as AgUiEvent;

    expect(() => appendAgentEvent('invalid-test', invalid)).toThrow(/Invalid AG-UI event/);
    expect(replayAgentEvents('invalid-test', 0)).toEqual([]);
    expect(getLastSequence('invalid-test')).toBe(0);
  });

  it('caps each session at 500 events while keeping sequences contiguous', () => {
    const base = buildInitialAgentEvents({
      workflow: 'metric-drilldown',
      role: 'viewer',
      sessionId: 'ring-test',
    })[0];

    for (let index = 0; index < 501; index += 1) {
      appendAgentEvent('ring-test', { ...base, eventId: `ring-${index}`, sequence: undefined });
    }

    const replay = replayAgentEvents('ring-test', 0);
    expect(replay).toHaveLength(500);
    expect(replay[0].sequence).toBe(2);
    expect(replay[499].sequence).toBe(501);
    expect(replay.every((event, index) => event.sequence === index + 2)).toBe(true);
  });
});
