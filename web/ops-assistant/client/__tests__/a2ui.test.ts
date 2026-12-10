import { describe, expect, it } from 'vitest';
import { isA2UiAction, isA2UiComponent, isA2UiEnvelope } from '../lib/a2ui';
import { isAgUiEvent } from '../lib/agui';
import type { A2UiEnvelope, AgUiEvent } from '../types/protocol';

const validEnvelope: A2UiEnvelope = {
  version: '1.0',
  surface: 'main',
  layout: {
    type: 'stack',
    components: [
      {
        id: 'title',
        kind: 'text',
        props: { title: 'Alert Triage', body: 'Prioritize active alerts.' },
      },
    ],
  },
  actions: [{ id: 'ack', label: 'Acknowledge', intent: 'alerts.acknowledge', confirm: true }],
  workflow: 'alert-triage',
  role: 'operator',
};

const validEvent: AgUiEvent = {
  version: '1.0',
  eventId: 'evt_1',
  timestamp: new Date().toISOString(),
  kind: 'agent.ui.replace',
  payload: { envelope: validEnvelope },
};

describe('A2UI runtime guards', () => {
  it('accepts a valid envelope with components and actions', () => {
    expect(isA2UiEnvelope(validEnvelope)).toBe(true);
    expect(isA2UiComponent(validEnvelope.layout.components[0])).toBe(true);
    expect(isA2UiAction(validEnvelope.actions?.[0])).toBe(true);
  });

  it('rejects missing surfaces, layout types, component kinds and actions', () => {
    expect(isA2UiEnvelope({ ...validEnvelope, surface: 'nope' })).toBe(false);
    expect(isA2UiEnvelope({ ...validEnvelope, layout: { type: 'wat', components: [] } })).toBe(
      false
    );
    expect(
      isA2UiEnvelope({
        ...validEnvelope,
        layout: {
          type: 'stack',
          components: [{ id: 'bad', kind: 'wat', props: {} }],
        },
      })
    ).toBe(false);
    expect(
      isA2UiEnvelope({
        ...validEnvelope,
        actions: [{ id: 'bad', label: 'Bad', intent: 42 }],
      })
    ).toBe(false);
  });

  it('rejects invalid component props and action payloads at the guard boundary', () => {
    expect(isA2UiComponent({ id: 'bad', kind: 'text', props: null })).toBe(false);
    expect(isA2UiAction({ id: 'bad', label: 'Bad', intent: 'x', confirm: 'yes' })).toBe(false);
  });

  it('accepts valid AG-UI events and rejects malformed ones', () => {
    expect(isAgUiEvent(validEvent)).toBe(true);
    expect(isAgUiEvent({ ...validEvent, eventId: '' })).toBe(false);
    expect(isAgUiEvent({ ...validEvent, timestamp: 'not-a-date' })).toBe(false);
    expect(isAgUiEvent({ ...validEvent, kind: 'agent.unknown' })).toBe(false);
    expect(isAgUiEvent({ ...validEvent, sequence: '1' })).toBe(false);
  });
});
