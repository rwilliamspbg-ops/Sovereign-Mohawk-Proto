// @vitest-environment jsdom
import React from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom/vitest';
import axios from 'axios';
import App from '../App';
import type {
  A2UiAction,
  A2UiComponent,
  A2UiEnvelope,
  AgUiEvent,
  AgentRole,
  AgentWorkflow,
} from '../types/protocol';

const baseEnvelope = {
  version: '1.0',
  surface: 'main' as const,
  layout: { type: 'stack' as const, components: [] as A2UiComponent[] },
  actions: [] as A2UiAction[],
  workflow: 'alert-triage' as AgentWorkflow,
  role: 'operator' as AgentRole,
};

function makeEnvelope(
  workflow: AgentWorkflow,
  role: AgentRole,
  components: A2UiComponent[],
  actions: A2UiAction[] = []
): A2UiEnvelope {
  return {
    ...baseEnvelope,
    workflow,
    role,
    layout: { ...baseEnvelope.layout, components },
    actions,
  };
}

const alertEnvelope = makeEnvelope(
  'alert-triage',
  'operator',
  [
    {
      id: 'alert-title',
      kind: 'text',
      props: {
        title: 'Alert Triage Workflow',
        body: 'Prioritize active alerts, identify blast radius, and execute first response.',
      },
    },
    {
      id: 'alert-alerts',
      kind: 'metric',
      props: { label: 'Active Alerts', value: 3, trend: 'up', severity: 'warning' },
    },
    {
      id: 'alert-services',
      kind: 'table',
      props: {
        columns: ['service', 'status', 'suggestedAction'],
        rows: [{ service: 'orders-service', status: 'degraded', suggestedAction: 'Open runbook' }],
      },
    },
  ],
  [
    { id: 'ack', label: 'Acknowledge Alerts', intent: 'alerts.acknowledge', confirm: true },
    { id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' },
  ]
);

const metricEnvelope = makeEnvelope(
  'metric-drilldown',
  'operator',
  [
    {
      id: 'metric-title',
      kind: 'text',
      props: {
        title: 'Metric Drill-Down',
        body: 'Inspect service-level resource and latency signals, then drill into the runbook.',
      },
    },
    {
      id: 'metric-chart',
      kind: 'chart',
      props: {
        data: [
          { time: '00:00', cpu: 38, memory: 54, latency: 42 },
          { time: '00:01', cpu: 45, memory: 57, latency: 51 },
        ],
        xKey: 'time',
        series: [
          { key: 'cpu', name: 'CPU %', color: '#f59e0b' },
          { key: 'memory', name: 'Memory %', color: '#3b82f6' },
        ],
        width: 320,
        height: 160,
      },
    },
    {
      id: 'metric-services',
      kind: 'table',
      props: {
        columns: ['service', 'cpu'],
        rows: [{ service: 'api-gateway', cpu: '12' }],
      },
    },
  ],
  [
    { id: 'refresh', label: 'Refresh Drill-Down', intent: 'metrics.drilldown' },
    { id: 'timeline', label: 'Show Timeline', intent: 'timeline.show' },
  ]
);

const timelineEnvelope = makeEnvelope(
  'incident-timeline',
  'operator',
  [
    {
      id: 'timeline-title',
      kind: 'text',
      props: {
        title: 'Incident Timeline',
        body: 'Review the incident timeline and response state.',
      },
    },
    {
      id: 'incident-timeline',
      kind: 'timeline',
      props: {
        items: [
          {
            id: 'timeline-1',
            time: '-18m',
            severity: 'critical',
            title: 'Database connection saturation',
            description: 'Postgres primary connection pool reached 95% utilization.',
            status: 'mitigating',
          },
        ],
      },
    },
  ],
  [
    { id: 'ack-alerts', label: 'Acknowledge Alerts', intent: 'alerts.acknowledge', confirm: true },
    { id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' },
    { id: 'export-timeline', label: 'Export Timeline', intent: 'timeline.export' },
  ]
);

function runbookEnvelope(step: number, approved: boolean): A2UiEnvelope {
  const steps = [0, 1, 2, 3].map((index) => ({
    id: `step-${index}`,
    label: `Step ${index + 1}`,
    status: index < step ? 'complete' : index === step ? 'active' : 'pending',
  }));
  const approvals = [0, 1].map((index) => ({
    id: `approval-${index}`,
    label: `Approval ${index + 1}`,
    required: true,
    status: index < step ? 'approved' : 'pending',
  }));

  return makeEnvelope(
    'runbook',
    'operator',
    [
      {
        id: 'runbook-status',
        kind: 'text',
        props: {
          title: 'Runbook In Progress',
          body: approved
            ? `Step ${step + 1} of 4 approved.`
            : `Step ${step + 1} of 4 is active. Approve the current step or abort when the incident is contained.`,
        },
      },
      {
        id: 'runbook-stepper',
        kind: 'form',
        props: {
          title: 'Runbook In Progress',
          readOnly: false,
          steps,
          approvals,
          actions:
            step < 4
              ? [
                  {
                    id: 'approve-runbook',
                    label: 'Approve Step',
                    intent: 'runbook.approve',
                    confirm: true,
                  },
                  {
                    id: 'abort-runbook',
                    label: 'Abort Runbook',
                    intent: 'runbook.abort',
                    confirm: true,
                  },
                ]
              : [],
        },
      },
    ],
    [
      {
        id: 'ack-alerts',
        label: 'Acknowledge Alerts',
        intent: 'alerts.acknowledge',
        confirm: true,
      },
      { id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' },
    ]
  );
}

let eventCounter = 0;

function uiReplace(envelope: A2UiEnvelope): AgUiEvent {
  eventCounter += 1;
  return {
    version: '1.0',
    eventId: `intent-${eventCounter}`,
    timestamp: new Date().toISOString(),
    kind: 'agent.ui.replace',
    payload: { envelope },
  };
}

function buildInitialEvents(envelope: A2UiEnvelope, instanceId: number): AgUiEvent[] {
  const timestamp = new Date().toISOString();
  return [
    {
      version: '1.0',
      eventId: `stream-${instanceId}-start`,
      timestamp,
      kind: 'agent.tool.call.started',
      payload: { toolName: 'collect_incident_context' },
    },
    {
      version: '1.0',
      eventId: `stream-${instanceId}-delta`,
      timestamp,
      kind: 'agent.message.delta',
      payload: { text: 'Preparing the agent surface...' },
    },
    {
      version: '1.0',
      eventId: `stream-${instanceId}-ui`,
      timestamp,
      kind: 'agent.ui.replace',
      payload: { envelope },
    },
    {
      version: '1.0',
      eventId: `stream-${instanceId}-done`,
      timestamp,
      kind: 'agent.tool.call.completed',
      payload: { toolName: 'collect_incident_context', result: { surface: 'ready' } },
    },
    {
      version: '1.0',
      eventId: `stream-${instanceId}-state`,
      timestamp,
      kind: 'agent.state.changed',
      payload: { phase: 'surface.ready' },
    },
    {
      version: '1.0',
      eventId: `stream-${instanceId}-final`,
      timestamp,
      kind: 'agent.message.final',
      payload: { text: 'Surface ready.' },
    },
  ];
}

const fixtures: Record<AgentWorkflow, A2UiEnvelope> = {
  'alert-triage': alertEnvelope,
  'metric-drilldown': metricEnvelope,
  runbook: runbookEnvelope(1, false),
  'incident-timeline': timelineEnvelope,
};

class MockEventSource {
  static instances: MockEventSource[] = [];
  private static nextId = 0;

  readonly url: string;
  readonly instanceId = ++MockEventSource.nextId;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  private listeners = new Map<string, Set<(event: MessageEvent) => void>>();

  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);

    const workflow =
      new URL(url, window.location.href).searchParams.get('workflow') ?? 'alert-triage';
    const envelope = fixtures[workflow as AgentWorkflow] ?? alertEnvelope;

    queueMicrotask(() => {
      for (const event of buildInitialEvents(envelope, this.instanceId)) {
        this.emit('ag-ui', event);
      }
      this.onopen?.();
    });
  }

  addEventListener(type: string, listener: (event: MessageEvent) => void): void {
    const listeners = this.listeners.get(type) ?? new Set();
    listeners.add(listener);
    this.listeners.set(type, listeners);
  }

  close(): void {
    this.listeners.clear();
  }

  emit(type: 'ag-ui', data: unknown): void {
    const message = { data: JSON.stringify(data) } as MessageEvent;
    for (const listener of this.listeners.get(type) ?? []) listener(message);
  }
}

class MockWebSocket {
  static instances: MockWebSocket[] = [];

  readonly url: string;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onclose: ((event: Event) => void) | null = null;
  readyState = 0;

  constructor(url: string) {
    this.url = url;
    MockWebSocket.instances.push(this);
    window.setTimeout(() => {
      this.readyState = 1;
      this.onopen?.({} as Event);
    }, 0);
  }

  addEventListener(): void {}
  removeEventListener(): void {}
  close(): void {
    this.readyState = 3;
  }
  send(): void {}
}

const summary = {
  status: 'healthy' as const,
  uptimePercent: 99.5,
  activeAlerts: 2,
  recentActions: ['Acknowledged alerts'],
};

const health = { status: 'healthy', checks: [] };

const metrics = {
  metrics: [{ name: 'request_rate', value: 42, timestamp: new Date().toISOString() }],
};

function jsonResponse(data: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => data,
    text: async () => JSON.stringify(data),
  };
}

const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
  const url = String(input);
  const method = init?.method ?? 'GET';

  if (url.includes('/api/ops/summary')) return jsonResponse(summary);
  if (url.includes('/api/health')) return jsonResponse(health);
  if (url.includes('/api/prometheus/health')) return jsonResponse(health);
  if (url.includes('/api/auth/status')) return jsonResponse({ authenticated: false });
  if (url.includes('/api/test-metrics')) return jsonResponse(metrics);

  if (url.includes('/api/agent/intent') && method === 'POST') {
    const body = JSON.parse(String(init?.body ?? '{}')) as { intent?: string };
    if (body.intent === 'runbook.approve') {
      const envelope = runbookEnvelope(2, true);
      return jsonResponse({
        success: true,
        message: 'Step 2 of 4 approved.',
        envelope,
        events: [uiReplace(envelope)],
      });
    }
    if (body.intent === 'alerts.acknowledge') {
      const envelope = runbookEnvelope(1, false);
      return jsonResponse({
        success: true,
        message: 'Alerts acknowledged. Starting the incident runbook.',
        envelope,
        events: [uiReplace(envelope)],
      });
    }
    return jsonResponse({ success: false, message: `Unsupported intent: ${body.intent}` }, 400);
  }

  return jsonResponse({}, 404);
});

describe('App smoke', () => {
  beforeEach(() => {
    eventCounter = 0;
    MockEventSource.instances = [];
    MockWebSocket.instances = [];
    class MockResizeObserver {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
    vi.stubGlobal('ResizeObserver', MockResizeObserver);
    vi.stubGlobal('EventSource', MockEventSource);
    vi.stubGlobal('WebSocket', MockWebSocket);
    vi.stubGlobal('fetch', fetchMock);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    vi.spyOn(axios, 'get').mockRejectedValue(new Error('Grafana unavailable'));
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('streams the alert surface, switches workflows and runs a runbook approval', async () => {
    render(<App chatEnabled={false} />);

    expect(screen.getByText('Chat is not configured')).toBeInTheDocument();
    expect(await screen.findByText(/Prioritize active alerts/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Acknowledge Alerts' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Metric Drill-Down' }));
    expect(await screen.findByText(/Inspect service-level resource/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Metric Drill-Down' })).toHaveClass('active');

    fireEvent.click(screen.getByRole('button', { name: 'Runbook' }));
    expect(await screen.findByText(/Step 2 of 4 is active/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Approve Step' }));
    expect(await screen.findByText(/Step 2 of 4 approved/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Incident Timeline' }));
    expect(await screen.findByText('Database connection saturation')).toBeInTheDocument();
  });

  it('renders the Metrics, Dashboards and Health views', async () => {
    render(<App chatEnabled={false} />);

    fireEvent.click(screen.getByRole('button', { name: 'Metrics View' }));
    expect(await screen.findByText('System Metrics')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Grafana Dashboards' }));
    expect(await screen.findByText('Grafana Dashboards')).toBeInTheDocument();
    expect(screen.getByText(/unavailable|failed/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'System Health' }));
    expect(await screen.findByText('System Health')).toBeInTheDocument();
  });
});
