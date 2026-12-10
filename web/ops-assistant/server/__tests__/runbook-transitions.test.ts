import { describe, expect, it } from 'vitest';
import { executeAgentIntent, setRunbookStep } from '../agent-surfaces.js';

const base = {
  workflow: 'runbook' as const,
  role: 'operator' as const,
};

function approve(sessionId: string, runbookStep: number) {
  return executeAgentIntent({
    ...base,
    intent: 'runbook.approve',
    sessionId,
    runbookStep,
  });
}

describe('runbook transition guards', () => {
  it('rejects approval after abort with 409 and no events', () => {
    const sessionId = `abort-approve-${Date.now()}`;
    setRunbookStep(sessionId, 2);

    const aborted = executeAgentIntent({
      ...base,
      intent: 'runbook.abort',
      sessionId,
      runbookStep: 2,
    });
    expect(aborted.success).toBe(true);
    expect(aborted.nextRunbookStep).toBe(-1);

    const result = approve(sessionId, -1);
    expect(result.success).toBe(false);
    expect(result.status).toBe(409);
    expect(result.code).toBe('runbook_aborted');
    expect(result.events).toEqual([]);
    expect(result.envelope).toBeUndefined();
  });

  it('rejects approval when the runbook is already complete with 409', () => {
    const sessionId = `complete-approve-${Date.now()}`;
    setRunbookStep(sessionId, 4);

    const result = approve(sessionId, 4);
    expect(result.success).toBe(false);
    expect(result.status).toBe(409);
    expect(result.code).toBe('runbook_complete');
    expect(result.events).toEqual([]);
  });

  it('rejects out-of-range runbook cursors with 400', () => {
    const sessionId = `bad-step-${Date.now()}`;

    expect(approve(sessionId, 100)).toMatchObject({
      success: false,
      status: 400,
      code: 'invalid_runbook_step',
    });
    expect(approve(sessionId, -2)).toMatchObject({
      success: false,
      status: 400,
      code: 'invalid_runbook_step',
    });
  });

  it('acknowledging resumes at the current step instead of resetting it', () => {
    const sessionId = `ack-resume-${Date.now()}`;
    setRunbookStep(sessionId, 2);

    const result = executeAgentIntent({
      ...base,
      intent: 'alerts.acknowledge',
      sessionId,
      runbookStep: 2,
    });

    expect(result.success).toBe(true);
    expect(result.nextRunbookStep).toBe(2);
    expect(result.message).toContain('resumed at step 3 of 4');
    const form = result.envelope?.layout.components.find((component) => component.kind === 'form');
    expect(form?.props.steps).toEqual(
      expect.arrayContaining([expect.objectContaining({ id: 'mitigate', status: 'active' })])
    );
  });

  it('allows an explicit restart after abort', () => {
    const sessionId = `restart-${Date.now()}`;
    setRunbookStep(sessionId, 2);

    expect(
      executeAgentIntent({ ...base, intent: 'runbook.abort', sessionId, runbookStep: 2 })
        .nextRunbookStep
    ).toBe(-1);

    const restarted = executeAgentIntent({
      ...base,
      intent: 'runbook.start',
      sessionId,
      runbookStep: -1,
    });
    expect(restarted.success).toBe(true);
    expect(restarted.nextRunbookStep).toBe(0);
  });

  it('rejects acknowledgement after abort with 409', () => {
    const sessionId = `ack-abort-${Date.now()}`;
    setRunbookStep(sessionId, -1);

    const result = executeAgentIntent({
      ...base,
      intent: 'alerts.acknowledge',
      sessionId,
      runbookStep: -1,
    });

    expect(result.success).toBe(false);
    expect(result.status).toBe(409);
    expect(result.code).toBe('runbook_aborted');
    expect(result.events).toEqual([]);
  });

  it('rejects acknowledgement after completion with 409', () => {
    const sessionId = `ack-complete-${Date.now()}`;
    setRunbookStep(sessionId, 4);

    const result = executeAgentIntent({
      ...base,
      intent: 'alerts.acknowledge',
      sessionId,
      runbookStep: 4,
    });

    expect(result.success).toBe(false);
    expect(result.status).toBe(409);
    expect(result.code).toBe('runbook_complete');
    expect(result.events).toEqual([]);
  });

  it('rejects restarting an in-progress runbook with 409', () => {
    const sessionId = `active-restart-${Date.now()}`;
    setRunbookStep(sessionId, 2);

    const result = executeAgentIntent({
      ...base,
      intent: 'runbook.start',
      sessionId,
      runbookStep: 2,
    });

    expect(result.success).toBe(false);
    expect(result.status).toBe(409);
    expect(result.code).toBe('runbook_active');
    expect(result.events).toEqual([]);
  });

  it('allows restart after completion', () => {
    const sessionId = `restart-complete-${Date.now()}`;
    setRunbookStep(sessionId, 4);

    const restarted = executeAgentIntent({
      ...base,
      intent: 'runbook.start',
      sessionId,
      runbookStep: 4,
    });
    expect(restarted.success).toBe(true);
    expect(restarted.nextRunbookStep).toBe(0);
  });
});
