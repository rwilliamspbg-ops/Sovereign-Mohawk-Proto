import React, { useState } from 'react';
import '../styles/a2ui.css';
import A2UIRenderer from './A2UIRenderer';
import ReplayPanel from './ReplayPanel';
import { AGENT_ROLES, AGENT_WORKFLOWS } from '../types/protocol';
import type {
  AgUiEvent,
  AgentRole,
  AgentWorkflow,
  A2UiAction,
  A2UiEnvelope,
} from '../types/protocol';
import type { ConnectionStatus } from '../hooks/useAgUiStream';

const WORKFLOW_LABELS: Record<AgentWorkflow, string> = {
  'alert-triage': 'Alert Triage',
  'metric-drilldown': 'Metric Drill-Down',
  runbook: 'Runbook',
  'incident-timeline': 'Incident Timeline',
};

const ROLE_LABELS: Record<AgentRole, string> = {
  operator: 'Operator',
  viewer: 'Viewer',
};

interface AgentWorkflowSurfaceProps {
  envelope: A2UiEnvelope | null;
  surfaceError: string | null;
  busyIntent: string | null;
  intentMessage: string | null;
  connectionStatus: ConnectionStatus;
  retryCount: number;
  lastError: string | null;
  workflow: AgentWorkflow;
  role: AgentRole;
  events: AgUiEvent[];
  onAction: (action: A2UiAction) => void;
  onWorkflowChange: (workflow: AgentWorkflow) => void;
  onRoleChange: (role: AgentRole) => void;
  onReconnect: () => void;
  onReplayLatest: () => void;
}

const AgentWorkflowSurface: React.FC<AgentWorkflowSurfaceProps> = ({
  envelope,
  surfaceError,
  busyIntent,
  intentMessage,
  connectionStatus,
  retryCount,
  lastError,
  workflow,
  role,
  events,
  onAction,
  onWorkflowChange,
  onRoleChange,
  onReconnect,
  onReplayLatest,
}) => {
  const [debug, setDebug] = useState(false);

  const statusLabel =
    connectionStatus === 'open'
      ? 'Live'
      : connectionStatus === 'reconnecting'
        ? `Reconnecting (attempt ${retryCount})`
        : connectionStatus === 'closed'
          ? 'Offline'
          : 'Connecting';

  return (
    <div className="agent-workflow-panel">
      <div className="agent-workflow-header">
        <h3>Agent Workflow Surface</h3>
        <div className="agent-workflow-toolbar">
          <span className={`stream-status ${connectionStatus}`}>Stream: {statusLabel}</span>
          <button
            type="button"
            className="secondary-button"
            onClick={onReconnect}
            disabled={connectionStatus === 'open'}
          >
            Reconnect
          </button>
          <button
            type="button"
            className="secondary-button"
            aria-pressed={debug}
            onClick={() => setDebug((current) => !current)}
          >
            {debug ? 'Hide debug events' : 'Debug events'}
          </button>
        </div>
      </div>

      {(lastError || surfaceError) && (
        <div className="agent-workflow-notice" role="status">
          {surfaceError ?? lastError}
        </div>
      )}

      <div className="agent-workflow-controls">
        <div className="workflow-picker" role="group" aria-label="Agent workflow">
          {AGENT_WORKFLOWS.map((candidate) => (
            <button
              key={candidate}
              type="button"
              className={`workflow-button ${workflow === candidate ? 'active' : ''}`}
              aria-pressed={workflow === candidate}
              onClick={() => onWorkflowChange(candidate)}
            >
              {WORKFLOW_LABELS[candidate]}
            </button>
          ))}
        </div>
        <label className="role-picker">
          Role
          <select value={role} onChange={(event) => onRoleChange(event.target.value as AgentRole)}>
            {AGENT_ROLES.map((candidate) => (
              <option key={candidate} value={candidate}>
                {ROLE_LABELS[candidate]}
              </option>
            ))}
          </select>
        </label>
      </div>

      <A2UIRenderer
        envelope={envelope}
        busyIntent={busyIntent}
        onAction={onAction}
        error={surfaceError}
      />

      {intentMessage && <p className="intent-message">{intentMessage}</p>}
      <p className="event-count">AG-UI events received: {events.length}</p>

      {debug && <ReplayPanel events={events} onReplayLatest={onReplayLatest} />}
    </div>
  );
};

export default AgentWorkflowSurface;
