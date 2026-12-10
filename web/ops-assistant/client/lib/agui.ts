import type { AgUiEvent } from '../types/protocol';

const EVENT_KINDS = new Set<AgUiEvent['kind']>([
  'agent.message.delta',
  'agent.message.final',
  'agent.tool.call.started',
  'agent.tool.call.completed',
  'agent.tool.call.failed',
  'agent.ui.patch',
  'agent.ui.replace',
  'agent.state.changed',
]);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isAgUiEvent(value: unknown): value is AgUiEvent {
  if (!isRecord(value)) return false;
  if (typeof value.version !== 'string' || !/^1\.\d+$/.test(value.version)) return false;
  if (typeof value.eventId !== 'string' || value.eventId.length === 0) return false;
  if (typeof value.timestamp !== 'string' || Number.isNaN(Date.parse(value.timestamp)))
    return false;
  if (typeof value.kind !== 'string' || !EVENT_KINDS.has(value.kind as AgUiEvent['kind']))
    return false;
  if (!isRecord(value.payload)) return false;
  if (value.sequence !== undefined && typeof value.sequence !== 'number') return false;
  if (value.meta !== undefined && !isRecord(value.meta)) return false;
  if (value.sessionId !== undefined && typeof value.sessionId !== 'string') return false;
  if (value.runId !== undefined && typeof value.runId !== 'string') return false;
  return true;
}
