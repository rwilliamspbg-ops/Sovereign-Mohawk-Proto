import { AgUiEvent, AgUiEventSchema } from './protocol/types.js';

const MAX_EVENTS = 500;

interface SessionLog {
  nextSequence: number;
  events: AgUiEvent[];
}

const logs = new Map<string, SessionLog>();

function getLog(sessionId: string): SessionLog {
  let log = logs.get(sessionId);
  if (!log) {
    log = { nextSequence: 1, events: [] };
    logs.set(sessionId, log);
  }
  return log;
}

export function appendAgentEvent(sessionId: string, event: AgUiEvent): AgUiEvent {
  if (!sessionId) {
    throw new Error('sessionId is required to append an AG-UI event');
  }

  const log = getLog(sessionId);
  const sequenced: AgUiEvent = { ...event, sequence: log.nextSequence };
  const validated = AgUiEventSchema.safeParse(sequenced);

  if (!validated.success) {
    throw new Error(`Invalid AG-UI event for session ${sessionId}: ${validated.error.message}`);
  }

  log.events.push(validated.data);
  if (log.events.length > MAX_EVENTS) {
    log.events.splice(0, log.events.length - MAX_EVENTS);
  }
  log.nextSequence += 1;

  return validated.data;
}

export function replayAgentEvents(sessionId: string, afterSequence = 0): AgUiEvent[] {
  const log = logs.get(sessionId);
  if (!log) {
    return [];
  }

  return log.events.filter((event) => (event.sequence ?? 0) > afterSequence);
}

export function getLastSequence(sessionId: string): number {
  const log = logs.get(sessionId);
  return log?.nextSequence ? log.nextSequence - 1 : 0;
}

export function resetAgentEventLog(sessionId?: string): void {
  if (sessionId) {
    logs.delete(sessionId);
    return;
  }
  logs.clear();
}
