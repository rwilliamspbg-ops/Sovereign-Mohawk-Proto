import { describe, expect, it } from 'vitest';
import {
  AGENT_ROLES,
  AGENT_WORKFLOWS,
  A2UiEnvelope,
  A2UiEnvelopeSchema,
} from '../protocol/types.js';
import {
  buildAgentSurface,
  buildInitialAgentEvents,
  executeAgentIntent,
  getRunbookStep,
  setRunbookStep,
} from '../agent-surfaces.js';

function formProps(envelope: A2UiEnvelope): Record<string, any> {
  const form = envelope.layout.components.find((component) => component.kind === 'form');
  if (!form || form.kind !== 'form') {
    throw new Error('Expected a runbook form component');
  }
  return form.props as Record<string, any>;
}

function actionIntents(envelope: A2UiEnvelope): string[] {
  return (envelope.actions ?? []).map((action) => action.intent);
}

describe('buildAgentSurface', () => {
  it.each(AGENT_WORKFLOWS)('builds a valid %s envelope for both roles', (workflow) => {
    for (const role of AGENT_ROLES) {
      const envelope = buildAgentSurface({ workflow, role });

      expect(A2UiEnvelopeSchema.parse(envelope)).toEqual(envelope);
      expect(envelope.workflow).toBe(workflow);
      expect(envelope.role).toBe(role);
      expect(envelope.layout.components.length).toBeGreaterThan(0);
      expect(envelope.layout.type).toBe('stack');
    }
  });

  it('surfaces the right component kinds for each workflow', () => {
    const kinds = (workflow: (typeof AGENT_WORKFLOWS)[number]) =>
      buildAgentSurface({ workflow, role: 'operator' }).layout.components.map(
        (component) => component.kind
      );

    expect(kinds('alert-triage')).toEqual(expect.arrayContaining(['text', 'metric', 'table']));
    expect(kinds('metric-drilldown')).toEqual(expect.arrayContaining(['chart', 'table']));
    expect(kinds('runbook')).toEqual(expect.arrayContaining(['form']));
    expect(kinds('incident-timeline')).toEqual(expect.arrayContaining(['timeline']));
  });

  it('hides mutating actions from viewers but keeps non-mutating ones', () => {
    const viewer = buildAgentSurface({ workflow: 'alert-triage', role: 'viewer' });
    const viewerIntents = actionIntents(viewer);

    expect(viewerIntents).not.toContain('alerts.acknowledge');
    expect(viewerIntents).not.toContain('runbook.start');
    expect(viewerIntents).toContain('dashboard.open.orders');

    const operator = buildAgentSurface({ workflow: 'alert-triage', role: 'operator' });
    expect(actionIntents(operator)).toEqual(
      expect.arrayContaining(['alerts.acknowledge', 'runbook.start', 'dashboard.open.orders'])
    );
  });

  it('renders the runbook form read-only for viewers and operable for operators', () => {
    const viewer = buildAgentSurface({ workflow: 'runbook', role: 'viewer' });
    const viewerForm = formProps(viewer);

    expect(viewerForm.readOnly).toBe(true);
    expect(viewerForm.actions).toEqual([]);
    expect(actionIntents(viewer)).not.toContain('runbook.approve');
    expect(actionIntents(viewer)).not.toContain('runbook.abort');

    const operator = buildAgentSurface({ workflow: 'runbook', role: 'operator' });
    const operatorForm = formProps(operator);

    expect(operatorForm.readOnly).toBe(false);
    expect(operatorForm.actions.map((action: { intent: string }) => action.intent)).toEqual(
      expect.arrayContaining(['runbook.approve', 'runbook.abort'])
    );
  });

  it('exposes step-aware runbook surfaces and completes at the final step', () => {
    const nearComplete = buildAgentSurface({
      workflow: 'runbook',
      role: 'operator',
      context: { runbookStep: 3 },
    });
    const nearCompleteForm = formProps(nearComplete);
    expect(nearCompleteForm.steps.map((step: { status: string }) => step.status)).toEqual([
      'complete',
      'complete',
      'complete',
      'active',
    ]);

    const complete = buildAgentSurface({
      workflow: 'runbook',
      role: 'operator',
      context: { runbookStep: 4 },
    });
    const completeForm = formProps(complete);

    expect(completeForm.title).toBe('Runbook Complete');
    expect(completeForm.actions).toEqual([]);
    expect(completeForm.steps.every((step: { status: string }) => step.status === 'complete')).toBe(
      true
    );
  });
});

describe('buildInitialAgentEvents', () => {
  it('builds a six-event initial stream with a valid replace envelope', () => {
    const events = buildInitialAgentEvents({
      workflow: 'metric-drilldown',
      role: 'viewer',
      sessionId: 'surface-test',
    });

    expect(events).toHaveLength(6);
    expect(events.map((event) => event.kind)).toEqual([
      'agent.tool.call.started',
      'agent.message.delta',
      'agent.ui.replace',
      'agent.tool.call.completed',
      'agent.state.changed',
      'agent.message.final',
    ]);

    const replace = A2UiEnvelopeSchema.parse(events[2].payload.envelope);
    expect(A2UiEnvelopeSchema.parse(replace)).toEqual(replace);
    expect(replace.workflow).toBe('metric-drilldown');
    expect(replace.role).toBe('viewer');
  });
});

describe('executeAgentIntent', () => {
  const base = {
    workflow: 'alert-triage' as const,
    role: 'operator' as const,
    sessionId: 'intent-test',
  };

  it('acknowledging alerts opens the runbook at step 0', () => {
    const result = executeAgentIntent({ ...base, intent: 'alerts.acknowledge' });

    expect(result.success).toBe(true);
    expect(result.envelope?.workflow).toBe('runbook');
    expect(result.nextRunbookStep).toBe(0);
    expect(result.events).toHaveLength(6);

    const replace = A2UiEnvelopeSchema.parse(result.events[2].payload.envelope);
    expect(A2UiEnvelopeSchema.parse(replace)).toEqual(replace);
    expect(replace.workflow).toBe('runbook');
  });

  it('advances the runbook one step per approval and completes at four', () => {
    let step = 0;
    const messages: string[] = [];

    for (let index = 0; index < 4; index += 1) {
      const result = executeAgentIntent({ ...base, intent: 'runbook.approve', runbookStep: step });

      expect(result.success).toBe(true);
      expect(result.nextRunbookStep).toBe(step + 1);
      if (step < 3) {
        expect(result.message).toContain(`Step ${step + 1} of 4 approved`);
      } else {
        expect(result.message).toContain('complete');
      }

      const form = formProps(result.envelope!);
      expect(
        form.steps.filter((item: { status: string }) => item.status === 'complete')
      ).toHaveLength(step + 1);

      if (step < 3) {
        expect(form.actions.map((action: { intent: string }) => action.intent)).toContain(
          'runbook.approve'
        );
      } else {
        expect(form.actions).toEqual([]);
      }

      step += 1;
      messages.push(result.message);
    }

    expect(messages[3]).toContain('complete');
    expect(step).toBe(4);
  });

  it('aborts the runbook and blocks future steps', () => {
    const result = executeAgentIntent({ ...base, intent: 'runbook.abort', runbookStep: 2 });

    expect(result.success).toBe(true);
    expect(result.nextRunbookStep).toBe(-1);
    expect(result.envelope?.workflow).toBe('runbook');

    const form = formProps(result.envelope!);
    expect(form.steps.every((step: { status: string }) => step.status === 'blocked')).toBe(true);
    expect(form.actions.map((action: { intent: string }) => action.intent)).toContain(
      'runbook.start'
    );
  });

  it('routes metric and timeline intents without mutating runbook state', () => {
    const metric = executeAgentIntent({ ...base, intent: 'metrics.drilldown', runbookStep: 2 });
    expect(metric.success).toBe(true);
    expect(metric.envelope?.workflow).toBe('metric-drilldown');
    expect(metric.nextRunbookStep).toBe(2);

    const timeline = executeAgentIntent({ ...base, intent: 'timeline.show', runbookStep: 2 });
    expect(timeline.success).toBe(true);
    expect(timeline.envelope?.workflow).toBe('incident-timeline');
    expect(timeline.nextRunbookStep).toBe(2);
  });

  it('rejects unsupported intents with no events', () => {
    const result = executeAgentIntent({ ...base, intent: 'delete.everything' });

    expect(result.success).toBe(false);
    expect(result.events).toEqual([]);
    expect(result.message).toContain('Unsupported intent');
    expect(result.envelope).toBeUndefined();
  });
});

describe('runbook progress store', () => {
  it('stores and reads the runbook step per session', () => {
    const sessionId = `progress-${Date.now()}`;

    expect(getRunbookStep(sessionId)).toBe(0);
    setRunbookStep(sessionId, 2);
    expect(getRunbookStep(sessionId)).toBe(2);
    setRunbookStep(sessionId, -1);
    expect(getRunbookStep(sessionId)).toBe(-1);
  });
});
