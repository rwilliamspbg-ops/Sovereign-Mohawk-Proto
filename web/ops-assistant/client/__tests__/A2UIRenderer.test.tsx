// @vitest-environment jsdom
import React from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom/vitest';
import A2UIRenderer from '../components/A2UIRenderer';
import type {
  A2UiAction,
  A2UiComponent,
  A2UiEnvelope,
  AgentRole,
  AgentWorkflow,
} from '../types/protocol';

class MockResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}

vi.stubGlobal('ResizeObserver', MockResizeObserver);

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
          { time: '00:02', cpu: 52, memory: 61, latency: 66 },
        ],
        xKey: 'time',
        series: [
          { key: 'cpu', name: 'CPU %', color: '#f59e0b' },
          { key: 'memory', name: 'Memory %', color: '#3b82f6' },
          { key: 'latency', name: 'Latency ms', color: '#10b981' },
        ],
        width: 320,
        height: 160,
      },
    },
    {
      id: 'metric-services',
      kind: 'table',
      props: {
        columns: ['service', 'cpu', 'memory', 'latency', 'errorRate'],
        rows: [
          { service: 'api-gateway', cpu: '12', memory: '31', latency: '24', errorRate: '0.1' },
        ],
      },
    },
  ],
  [
    { id: 'refresh', label: 'Refresh Drill-Down', intent: 'metrics.drilldown' },
    { id: 'timeline', label: 'Show Timeline', intent: 'timeline.show' },
  ]
);

const runbookSteps = [
  { id: 'confirm-impact', label: 'Confirm impact and blast radius', status: 'complete' },
  { id: 'check-latency', label: 'Check latency and dependency health', status: 'active' },
  { id: 'mitigate', label: 'Apply mitigation or roll back', status: 'pending' },
  { id: 'verify-recovery', label: 'Verify recovery and close the incident', status: 'pending' },
];

const runbookApprovals = [
  {
    id: 'approve-mitigation',
    label: 'Approve mitigation change',
    required: true,
    status: 'pending',
  },
  {
    id: 'approve-verification',
    label: 'Approve verification and closure',
    required: true,
    status: 'pending',
  },
];

const runbookOperator = makeEnvelope(
  'runbook',
  'operator',
  [
    {
      id: 'runbook-status',
      kind: 'text',
      props: {
        title: 'Runbook In Progress',
        body: 'Step 2 of 4 is active. Approve the current step or abort when the incident is contained.',
      },
    },
    {
      id: 'runbook-stepper',
      kind: 'form',
      props: {
        title: 'Runbook In Progress',
        readOnly: false,
        steps: runbookSteps,
        approvals: runbookApprovals,
        actions: [
          {
            id: 'approve-runbook',
            label: 'Approve Step',
            intent: 'runbook.approve',
            confirm: true,
          },
          { id: 'abort-runbook', label: 'Abort Runbook', intent: 'runbook.abort', confirm: true },
        ],
      },
    },
  ],
  [
    { id: 'ack-alerts', label: 'Acknowledge Alerts', intent: 'alerts.acknowledge', confirm: true },
    { id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' },
  ]
);

const runbookViewer = makeEnvelope(
  'runbook',
  'viewer',
  [
    {
      id: 'runbook-status',
      kind: 'text',
      props: { title: 'Runbook Viewer', body: 'Read-only runbook view for this role.' },
    },
    {
      id: 'runbook-stepper',
      kind: 'form',
      props: {
        title: 'Runbook Viewer',
        readOnly: true,
        steps: runbookSteps,
        approvals: runbookApprovals,
        actions: [],
      },
    },
  ],
  [{ id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' }]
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
          {
            id: 'timeline-2',
            time: '-4m',
            severity: 'info',
            title: 'Runbook step approved',
            description: 'Operator approved the connection-pool mitigation step.',
            status: 'complete',
          },
        ],
      },
    },
    {
      id: 'timeline-services',
      kind: 'table',
      props: {
        columns: ['service', 'status', 'lastSeen'],
        rows: [{ service: 'postgres-primary', status: 'degraded', lastSeen: '-4m' }],
      },
    },
  ],
  [
    { id: 'ack-alerts', label: 'Acknowledge Alerts', intent: 'alerts.acknowledge', confirm: true },
    { id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' },
    { id: 'export-timeline', label: 'Export Timeline', intent: 'timeline.export' },
  ]
);

describe('A2UIRenderer', () => {
  afterEach(() => {
    cleanup();
  });

  it('renders alert triage metrics, tables and actions', () => {
    const onAction = vi.fn();
    render(<A2UIRenderer envelope={alertEnvelope} onAction={onAction} />);

    expect(screen.getByText('Alert Triage Workflow')).toBeInTheDocument();
    expect(screen.getByText('Active Alerts')).toBeInTheDocument();
    expect(screen.getByText('orders-service')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Acknowledge Alerts' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Acknowledge Alerts' }));
    expect(onAction).toHaveBeenCalledWith(alertEnvelope.actions?.[0]);
  });

  it('renders metric charts and service tables', () => {
    const { container } = render(<A2UIRenderer envelope={metricEnvelope} onAction={vi.fn()} />);

    expect(container.querySelector('.a2ui-chart svg')).toBeInTheDocument();
    expect(screen.getByText('api-gateway')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Refresh Drill-Down' })).toBeInTheDocument();
  });

  it('renders operable runbook steps and form actions', () => {
    const onAction = vi.fn();
    render(<A2UIRenderer envelope={runbookOperator} onAction={onAction} />);

    expect(screen.getByText(/Step 2 of 4 is active/)).toBeInTheDocument();
    expect(screen.getByText('Check latency and dependency health')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Approve Step' }));
    expect(onAction).toHaveBeenCalledWith(
      expect.objectContaining({ intent: 'runbook.approve', confirm: true })
    );
  });

  it('renders runbook forms read-only for viewers', () => {
    const onAction = vi.fn();
    render(<A2UIRenderer envelope={runbookViewer} onAction={onAction} />);

    expect(screen.getByText(/Read-only view: approvals are disabled/)).toBeInTheDocument();
    expect(screen.getByText(/No actions are available in read-only mode/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Approve Step' })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Show Timeline' }));
    expect(onAction).toHaveBeenCalledWith(expect.objectContaining({ intent: 'timeline.show' }));
  });

  it('renders timeline events and export actions', () => {
    const onAction = vi.fn();
    render(<A2UIRenderer envelope={timelineEnvelope} onAction={onAction} />);

    expect(screen.getByText('Database connection saturation')).toBeInTheDocument();
    expect(screen.getByText('postgres-primary')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Export Timeline' }));
    expect(onAction).toHaveBeenCalledWith(expect.objectContaining({ intent: 'timeline.export' }));
  });

  it('shows a component fallback for invalid component props but keeps valid siblings', () => {
    const invalidEnvelope = makeEnvelope('alert-triage', 'operator', [
      { id: 'bad-text', kind: 'text', props: { title: 42, body: 99 } },
      { id: 'good-text', kind: 'text', props: { title: 'Good component', body: 'Still rendered' } },
    ]);

    render(<A2UIRenderer envelope={invalidEnvelope} onAction={vi.fn()} />);

    expect(screen.getByText(/Unsupported component: text/)).toBeInTheDocument();
    expect(screen.getByText('Good component')).toBeInTheDocument();
  });

  it('shows a readable surface fallback while waiting or on error', () => {
    const onAction = vi.fn();
    const { rerender } = render(<A2UIRenderer envelope={null} onAction={onAction} />);

    expect(screen.getByText(/Agent surface unavailable/)).toBeInTheDocument();
    expect(screen.getByText(/Waiting for the agent/)).toBeInTheDocument();

    rerender(<A2UIRenderer envelope={{ version: '1.0' } as A2UiEnvelope} onAction={onAction} />);
    expect(screen.getByText(/Waiting for the agent/)).toBeInTheDocument();

    rerender(<A2UIRenderer envelope={null} error="Sink unavailable" onAction={onAction} />);
    expect(screen.getByText('Sink unavailable')).toBeInTheDocument();
  });

  it('disables form actions while an intent is busy', () => {
    const onAction = vi.fn();
    render(
      <A2UIRenderer envelope={runbookOperator} busyIntent="runbook.approve" onAction={onAction} />
    );

    const approve = screen.getByRole('button', { name: 'Working...' });
    expect(approve).toBeDisabled();

    fireEvent.click(approve);
    expect(onAction).not.toHaveBeenCalled();
  });
});
