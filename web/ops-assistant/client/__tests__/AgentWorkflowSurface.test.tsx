// @vitest-environment jsdom
import React from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom/vitest';
import AgentWorkflowSurface from '../components/AgentWorkflowSurface';
import type { AgUiEvent, A2UiEnvelope, AgentRole, AgentWorkflow } from '../types/protocol';
import type { ConnectionStatus } from '../hooks/useAgUiStream';

class MockResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}

vi.stubGlobal('ResizeObserver', MockResizeObserver);

const runbookEnvelope: A2UiEnvelope = {
  version: '1.0',
  surface: 'main',
  workflow: 'runbook',
  role: 'operator',
  layout: {
    type: 'stack',
    components: [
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
          steps: [
            { id: 'confirm-impact', label: 'Confirm impact and blast radius', status: 'complete' },
            { id: 'check-latency', label: 'Check latency and dependency health', status: 'active' },
            { id: 'mitigate', label: 'Apply mitigation or roll back', status: 'pending' },
            {
              id: 'verify-recovery',
              label: 'Verify recovery and close the incident',
              status: 'pending',
            },
          ],
          approvals: [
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
          ],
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
  },
  actions: [
    { id: 'ack-alerts', label: 'Acknowledge Alerts', intent: 'alerts.acknowledge', confirm: true },
    { id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' },
  ],
};

const event: AgUiEvent = {
  version: '1.0',
  eventId: 'evt_1',
  timestamp: new Date().toISOString(),
  kind: 'agent.ui.replace',
  payload: { envelope: runbookEnvelope },
};

function renderSurface(overrides: Partial<Parameters<typeof AgentWorkflowSurface>[0]> = {}) {
  const props = {
    envelope: runbookEnvelope,
    surfaceError: null,
    busyIntent: null,
    intentMessage: null,
    connectionStatus: 'open' as ConnectionStatus,
    retryCount: 0,
    lastError: null,
    workflow: 'runbook' as AgentWorkflow,
    role: 'operator' as AgentRole,
    events: [event],
    onAction: vi.fn(),
    onWorkflowChange: vi.fn(),
    onRoleChange: vi.fn(),
    onReconnect: vi.fn(),
    onReplayLatest: vi.fn(),
    ...overrides,
  };

  return { ...render(<AgentWorkflowSurface {...props} />), props };
}

describe('AgentWorkflowSurface', () => {
  afterEach(() => {
    cleanup();
  });

  it('renders the workflow picker, role selector, stream status and runbook surface', () => {
    renderSurface();

    expect(screen.getByRole('heading', { name: 'Agent Workflow Surface' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Runbook' })).toHaveClass('active');
    expect(screen.getByLabelText('Role')).toHaveValue('operator');
    expect(screen.getByText('Stream: Live')).toBeInTheDocument();
    expect(screen.getByText(/Step 2 of 4 is active/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve Step' })).toBeInTheDocument();
  });

  it('reports workflow, role and reconnections to the parent', () => {
    const { props } = renderSurface({
      connectionStatus: 'reconnecting',
      retryCount: 1,
      lastError: 'Connection lost. Retrying...',
    });

    fireEvent.click(screen.getByRole('button', { name: 'Metric Drill-Down' }));
    expect(props.onWorkflowChange).toHaveBeenCalledWith('metric-drilldown');

    fireEvent.change(screen.getByLabelText('Role'), { target: { value: 'viewer' } });
    expect(props.onRoleChange).toHaveBeenCalledWith('viewer');

    fireEvent.click(screen.getByRole('button', { name: 'Reconnect' }));
    expect(props.onReconnect).toHaveBeenCalled();
  });

  it('toggles debug replay and replays the latest surface', () => {
    const { props } = renderSurface();

    fireEvent.click(screen.getByRole('button', { name: 'Debug events' }));
    expect(screen.getByRole('button', { name: 'Replay latest surface' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Replay latest surface' }));
    expect(props.onReplayLatest).toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Hide debug events' }));
    expect(screen.queryByRole('button', { name: 'Replay latest surface' })).not.toBeInTheDocument();
  });

  it('shows reconnect state, errors and disables actions while busy', () => {
    const { props } = renderSurface({
      connectionStatus: 'reconnecting',
      retryCount: 2,
      lastError: 'Connection lost. Retrying...',
      busyIntent: 'runbook.approve',
    });

    expect(screen.getByText('Stream: Reconnecting (attempt 2)')).toBeInTheDocument();
    expect(screen.getByText('Connection lost. Retrying...')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Working...' })).toBeDisabled();
    expect(props.onAction).not.toHaveBeenCalled();
  });

  it('shows an invalid-surface fallback when the agent publishes a bad envelope', () => {
    renderSurface({ surfaceError: 'The agent sent an invalid A2UI envelope.' });

    expect(screen.getAllByText('The agent sent an invalid A2UI envelope.').length).toBeGreaterThan(
      1
    );
    expect(screen.getByText(/Agent surface unavailable/)).toBeInTheDocument();
  });

  it('displays an intent message and offers a component action', () => {
    const { props } = renderSurface({ intentMessage: 'Step 1 of 4 approved.' });

    expect(screen.getByText('Step 1 of 4 approved.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Approve Step' }));
    expect(props.onAction).toHaveBeenCalledWith(
      expect.objectContaining({ intent: 'runbook.approve' })
    );
  });
});
