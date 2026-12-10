import { spawn, type ChildProcess } from 'node:child_process';
import net from 'node:net';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

type Role = 'viewer' | 'operator';

interface ServerHandle {
  base: string;
  stop: () => Promise<void>;
}

function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.unref();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      const port = typeof address === 'object' && address !== null ? address.port : 0;
      server.close(() => resolve(port));
    });
  });
}

async function waitForHealth(base: string): Promise<void> {
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`${base}/api/health`);
      if (response.ok) return;
    } catch {
      // Server not listening yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(`Timed out waiting for server at ${base}`);
}

async function startServer(role: Role): Promise<ServerHandle> {
  const port = await getFreePort();
  const child: ChildProcess = spawn(process.execPath, ['--import', 'tsx', 'server/index.ts'], {
    cwd: process.cwd(),
    env: {
      ...process.env,
      PORT: String(port),
      OPS_ASSISTANT_ROLE: role,
      GRAFANA_API_TOKEN: 'test-token',
      PROMETHEUS_URL: 'http://127.0.0.1:1',
      GRAFANA_URL: 'http://127.0.0.1:1',
    },
    stdio: 'ignore',
  });

  const base = `http://127.0.0.1:${port}`;
  await waitForHealth(base);

  return {
    base,
    stop: () =>
      new Promise<void>((resolve) => {
        if (child.exitCode !== null) {
          resolve();
          return;
        }
        child.once('exit', () => resolve());
        child.kill('SIGTERM');
      }),
  };
}

async function postIntent(
  base: string,
  body: Record<string, unknown>
): Promise<{ status: number; body: any }> {
  const response = await fetch(`${base}/api/agent/intent`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  return { status: response.status, body: (await response.json()) as any };
}

function activeStep(body: any): number {
  const form = body.envelope?.layout?.components?.find(
    (component: any) => component.kind === 'form'
  );
  return form?.props?.steps?.findIndex((step: any) => step.status === 'active') ?? -1;
}

describe('agent intent authorization and runbook state (HTTP)', () => {
  let viewer: ServerHandle;
  let operator: ServerHandle;

  beforeAll(async () => {
    viewer = await startServer('viewer');
    operator = await startServer('operator');
  }, 20000);

  afterAll(async () => {
    await Promise.all([viewer.stop(), operator.stop()]);
  });

  it('reports the effective server role', async () => {
    expect((await (await fetch(`${viewer.base}/api/agent/session`)).json()).role).toBe('viewer');
    expect((await (await fetch(`${operator.base}/api/agent/session`)).json()).role).toBe(
      'operator'
    );
  });

  it('denies mutating intents for a viewer even when the client claims operator and a step', async () => {
    const result = await postIntent(viewer.base, {
      intent: 'runbook.approve',
      sessionId: 'viewer-deny',
      workflow: 'runbook',
      role: 'operator',
      runbookStep: 0,
    });

    expect(result.status).toBe(403);
    expect(result.body).toMatchObject({ success: false, code: 'forbidden' });
  });

  it('allows non-mutating intents for viewers and ignores the client role in surfaces', async () => {
    const intent = await postIntent(viewer.base, {
      intent: 'timeline.show',
      sessionId: 'viewer-ok',
      workflow: 'runbook',
    });
    expect(intent.status).toBe(200);
    expect(intent.body.success).toBe(true);

    const surface = await fetch(
      `${viewer.base}/api/agent/ui?workflow=runbook&role=operator&sessionId=viewer-ui`
    );
    const body = (await surface.json()) as any;
    expect(body.envelope.role).toBe('viewer');
  });

  it('advances the runbook from server state and ignores a client-supplied cursor', async () => {
    const sessionId = 'operator-flow';

    const started = await postIntent(operator.base, {
      intent: 'runbook.start',
      sessionId,
      workflow: 'runbook',
    });
    expect(started.status).toBe(200);
    expect(activeStep(started.body)).toBe(0);

    const first = await postIntent(operator.base, {
      intent: 'runbook.approve',
      sessionId,
      workflow: 'runbook',
      role: 'viewer',
      runbookStep: 100,
    });
    expect(first.status).toBe(200);
    expect(first.body.message).toContain('Step 1 of 4 approved.');
    expect(activeStep(first.body)).toBe(1);

    const second = await postIntent(operator.base, {
      intent: 'runbook.approve',
      sessionId,
      workflow: 'runbook',
      runbookStep: 100,
    });
    expect(second.status).toBe(200);
    expect(second.body.message).toContain('Step 2 of 4 approved.');
    expect(activeStep(second.body)).toBe(2);
  });

  it('rejects approval after abort and allows an explicit restart', async () => {
    const sessionId = 'operator-abort';

    await postIntent(operator.base, { intent: 'runbook.start', sessionId, workflow: 'runbook' });
    await postIntent(operator.base, { intent: 'runbook.approve', sessionId, workflow: 'runbook' });

    const abort = await postIntent(operator.base, {
      intent: 'runbook.abort',
      sessionId,
      workflow: 'runbook',
    });
    expect(abort.status).toBe(200);

    const denied = await postIntent(operator.base, {
      intent: 'runbook.approve',
      sessionId,
      workflow: 'runbook',
    });
    expect(denied.status).toBe(409);
    expect(denied.body.code).toBe('runbook_aborted');

    const ackAfterAbort = await postIntent(operator.base, {
      intent: 'alerts.acknowledge',
      sessionId,
      workflow: 'runbook',
    });
    expect(ackAfterAbort.status).toBe(409);
    expect(ackAfterAbort.body.code).toBe('runbook_aborted');

    const restarted = await postIntent(operator.base, {
      intent: 'runbook.start',
      sessionId,
      workflow: 'runbook',
    });
    expect(restarted.status).toBe(200);
    expect(activeStep(restarted.body)).toBe(0);
  });

  it('denies viewer acknowledge and start attempts too', async () => {
    for (const intent of ['alerts.acknowledge', 'runbook.start', 'runbook.approve']) {
      const result = await postIntent(viewer.base, {
        intent,
        sessionId: `viewer-deny-${intent}`,
        workflow: 'runbook',
        role: 'operator',
        runbookStep: 0,
      });
      expect(result.status).toBe(403);
      expect(result.body.code).toBe('forbidden');
    }
  });

  it('rejects restarting an in-progress runbook and allows restart after completion', async () => {
    const sessionId = 'operator-active-restart';

    await postIntent(operator.base, { intent: 'runbook.start', sessionId, workflow: 'runbook' });
    await postIntent(operator.base, { intent: 'runbook.approve', sessionId, workflow: 'runbook' });

    const activeRestart = await postIntent(operator.base, {
      intent: 'runbook.start',
      sessionId,
      workflow: 'runbook',
    });
    expect(activeRestart.status).toBe(409);
    expect(activeRestart.body.code).toBe('runbook_active');

    for (let index = 0; index < 3; index += 1) {
      const approval = await postIntent(operator.base, {
        intent: 'runbook.approve',
        sessionId,
        workflow: 'runbook',
      });
      expect(approval.status).toBe(200);
    }

    const restart = await postIntent(operator.base, {
      intent: 'runbook.start',
      sessionId,
      workflow: 'runbook',
    });
    expect(restart.status).toBe(200);
    expect(activeStep(restart.body)).toBe(0);
  });

  it('rejects acknowledgement after completion with 409', async () => {
    const sessionId = 'operator-ack-complete';

    await postIntent(operator.base, { intent: 'runbook.start', sessionId, workflow: 'runbook' });
    for (let index = 0; index < 4; index += 1) {
      await postIntent(operator.base, {
        intent: 'runbook.approve',
        sessionId,
        workflow: 'runbook',
      });
    }

    const acknowledged = await postIntent(operator.base, {
      intent: 'alerts.acknowledge',
      sessionId,
      workflow: 'runbook',
    });
    expect(acknowledged.status).toBe(409);
    expect(acknowledged.body.code).toBe('runbook_complete');
  });

  it('rejects approval after completion with 409', async () => {
    const sessionId = 'operator-complete';

    await postIntent(operator.base, { intent: 'runbook.start', sessionId, workflow: 'runbook' });
    for (let index = 0; index < 4; index += 1) {
      const approval = await postIntent(operator.base, {
        intent: 'runbook.approve',
        sessionId,
        workflow: 'runbook',
      });
      expect(approval.status).toBe(200);
    }

    const denied = await postIntent(operator.base, {
      intent: 'runbook.approve',
      sessionId,
      workflow: 'runbook',
    });
    expect(denied.status).toBe(409);
    expect(denied.body.code).toBe('runbook_complete');
  });

  it('acknowledging mid-runbook does not reset the step', async () => {
    const sessionId = 'operator-ack';

    await postIntent(operator.base, { intent: 'runbook.start', sessionId, workflow: 'runbook' });
    await postIntent(operator.base, { intent: 'runbook.approve', sessionId, workflow: 'runbook' });
    await postIntent(operator.base, { intent: 'runbook.approve', sessionId, workflow: 'runbook' });

    const acknowledged = await postIntent(operator.base, {
      intent: 'alerts.acknowledge',
      sessionId,
      workflow: 'runbook',
    });
    expect(acknowledged.status).toBe(200);
    expect(acknowledged.body.message).toContain('resumed at step 3 of 4');
    expect(activeStep(acknowledged.body)).toBe(2);
  });
});
