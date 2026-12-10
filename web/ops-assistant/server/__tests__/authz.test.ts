import { afterEach, describe, expect, it } from 'vitest';
import { authorizeIntent, getServerRole } from '../authz.js';

describe('getServerRole', () => {
  const original = process.env.OPS_ASSISTANT_ROLE;

  afterEach(() => {
    if (original === undefined) {
      delete process.env.OPS_ASSISTANT_ROLE;
    } else {
      process.env.OPS_ASSISTANT_ROLE = original;
    }
  });

  it('defaults to viewer when unset or invalid', () => {
    delete process.env.OPS_ASSISTANT_ROLE;
    expect(getServerRole()).toBe('viewer');

    process.env.OPS_ASSISTANT_ROLE = 'admin';
    expect(getServerRole()).toBe('viewer');
  });

  it('reads operator from the environment', () => {
    process.env.OPS_ASSISTANT_ROLE = 'operator';
    expect(getServerRole()).toBe('operator');
  });
});

describe('authorizeIntent', () => {
  it('denies every mutating intent for viewers', () => {
    for (const intent of ['alerts.acknowledge', 'runbook.start', 'runbook.approve', 'runbook.abort']) {
      const result = authorizeIntent(intent, 'viewer');
      expect(result.ok).toBe(false);
      if (result.ok) continue;
      expect(result.status).toBe(403);
      expect(result.code).toBe('forbidden');
    }
  });

  it('allows mutating intents for operators', () => {
    expect(authorizeIntent('runbook.approve', 'operator')).toEqual({ ok: true, role: 'operator' });
    expect(authorizeIntent('runbook.abort', 'operator')).toEqual({ ok: true, role: 'operator' });
  });

  it('allows non-mutating intents for viewers', () => {
    expect(authorizeIntent('timeline.show', 'viewer')).toEqual({ ok: true, role: 'viewer' });
    expect(authorizeIntent('metrics.drilldown', 'viewer')).toEqual({ ok: true, role: 'viewer' });
  });
});