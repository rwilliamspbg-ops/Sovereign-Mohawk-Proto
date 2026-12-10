import React, { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react';
import { useCopilotAction } from '@copilotkit/react-core';
import AgentWorkflowSurface from './components/AgentWorkflowSurface';
import HealthStatus from './components/HealthStatus';
import MetricsView from './components/MetricsView';
import GrafanaDashboardView from './components/GrafanaDashboardView';
import { buildApiUrl, getRuntimeConfig } from './config';
import { fetchWithRetry } from './lib/retry';
import { useAgUiStream } from './hooks/useAgUiStream';
import type {
  AgUiEvent,
  A2UiAction,
  A2UiEnvelope,
  AgentRole,
  AgentWorkflow,
} from './types/protocol';
import '@copilotkit/react-ui/styles.css';
import './styles/app.css';

/**
 * CopilotChat is loaded on demand rather than statically imported.
 *
 * Its dependency tree is large and entirely chat-specific: @copilotkit/react-ui
 * pulls in streamdown, which pulls in mermaid (~83 MB installed, ~660 kB of
 * lazily-loaded diagram code), katex, shiki and the full syntax-highlighter
 * language registry. Statically importing it put ~1.5 MB of that into the
 * entry chunk that every operator downloads before the first paint -- including
 * the Metrics and Dashboards views, which never touch it.
 *
 * Deferring it means an unconfigured or chat-free deployment never downloads
 * any of it. The loading fallback is intentionally quiet: chat is the default
 * tab, so a spinner here would flash on every page load.
 */
const CopilotChat = lazy(() =>
  import('@copilotkit/react-ui').then((m) => ({ default: m.CopilotChat }))
);

/**
 * Enhanced Operations Assistant Application
 * Integrates CopilotKit chat, real-time metrics, and Grafana dashboards
 */

type ViewType = 'chat' | 'metrics' | 'dashboards' | 'health';

interface OpsSummary {
  status: 'healthy' | 'degraded' | 'down';
  uptimePercent: number;
  activeAlerts: number;
  recentActions: string[];
  federatedIntelligence?: {
    roundId: string;
    phase: string;
    progress: number;
    modelConfidence: number;
    driftScore: number;
    convergenceTrend: 'improving' | 'stable' | 'degrading';
    participatingNodes: number;
    honestNodeRatio: number;
    topContributors: Array<{
      nodeId: string;
      tier: string;
      region: string;
      objective: string;
      contributionScore: number;
      verificationWeight: number;
      attestationStatus: string;
      reasoning: string;
    }>;
    anomalies: Array<{
      nodeId: string;
      category: string;
      severity: string;
      score: number;
      evidence: string;
      recommendation: string;
    }>;
    recommendedAction: string;
    requiresConfirmation: boolean;
    reasoningTrail: string[];
  };
}

/**
 * Registers the CopilotKit actions this app exposes to the assistant.
 *
 * These must live in a child of <CopilotKit> because they are React hooks --
 * they cannot be called conditionally. main.tsx renders this component only
 * when a CopilotKit provider is actually available (i.e. a publicApiKey or
 * runtimeUrl was configured at build time); otherwise it is never mounted and
 * the CopilotKit hooks never run.
 *
 * Keeping them out of <App/> is what lets the metrics and dashboards tabs work
 * in an unconfigured deployment: previously these hooks were called
 * unconditionally, so a missing provider key threw during render and left the
 * whole page blank.
 */
const CopilotActions: React.FC = () => {
  useCopilotAction({
    name: 'queryMetric',
    description: 'Query Prometheus metrics with custom PromQL queries',
    parameters: [
      {
        name: 'query',
        description: 'PromQL query (e.g., "rate(http_requests_total[5m])")',
        type: 'string',
        required: true,
      },
      {
        name: 'timeRange',
        description: 'Time range back from now (e.g., "1h", "24h")',
        type: 'string',
      },
    ],
    handler: async ({ query, timeRange = '1h' }) => {
      try {
        const response = await fetch(buildApiUrl('/api/query'), {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ query, timeRange }),
        });
        const data = await response.json();
        return data;
      } catch (error) {
        return { error: error instanceof Error ? error.message : 'Query failed' };
      }
    },
  });

  useCopilotAction({
    name: 'explainDashboard',
    description: 'Analyze and explain a Grafana dashboard',
    parameters: [
      {
        name: 'dashboardUid',
        description: 'Dashboard UID (e.g., "v2-10-ops-overview")',
        type: 'string',
        required: true,
      },
    ],
    handler: async ({ dashboardUid }) => {
      try {
        const response = await fetch(buildApiUrl(`/api/grafana/dashboards/${dashboardUid}`));
        const data = await response.json();
        return data;
      } catch (error) {
        return { error: error instanceof Error ? error.message : 'Dashboard fetch failed' };
      }
    },
  });

  useCopilotAction({
    name: 'identifyAnomaly',
    description: 'Identify anomalies in metric data using statistical analysis',
    parameters: [
      {
        name: 'query',
        description: 'PromQL query to analyze for anomalies',
        type: 'string',
        required: true,
      },
      {
        name: 'threshold',
        description: 'Standard deviations from mean (default: 2)',
        type: 'number',
      },
    ],
    handler: async ({ query, threshold = 2 }) => {
      try {
        const response = await fetch(buildApiUrl('/api/query/instant'), {
          method: 'GET',
        });
        const data = await response.json();
        return { success: true, query, threshold, data };
      } catch (error) {
        return { error: error instanceof Error ? error.message : 'Anomaly detection failed' };
      }
    },
  });

  return null;
};

/**
 * Chat is CopilotKit-backed, so it needs a CopilotKit provider. When neither a
 * publicApiKey nor a runtimeUrl was configured at build time this panel explains
 * what is missing and how to enable it, instead of the page failing to render.
 */
const ChatUnavailable: React.FC = () => (
  <div className="chat-container">
    <div
      style={{
        padding: '1.5rem',
        border: '1px solid #e5e7eb',
        borderRadius: '8px',
        background: '#f9fafb',
        color: '#374151',
        fontSize: '0.9rem',
        lineHeight: 1.5,
      }}
    >
      <h3 style={{ marginTop: 0, fontSize: '1rem' }}>Chat is not configured</h3>
      <p style={{ marginBottom: '0.75rem' }}>
        The assistant chat is provided by CopilotKit and needs either a CopilotKit Cloud API key or
        a self-hosted CopilotKit runtime URL. This deployment serves its own agent surface at{' '}
        <code>/api/agent/events</code> and <code>/api/agent/intent</code>, but does not expose a
        CopilotKit runtime, so chat is disabled by default.
      </p>
      <p style={{ marginBottom: '0.5rem' }}>To enable it, set either of these at build time:</p>
      <ul style={{ margin: 0, paddingLeft: '1.25rem' }}>
        <li>
          <code>VITE_COPILOT_PUBLIC_API_KEY</code> — a CopilotKit Cloud public key
        </li>
        <li>
          <code>VITE_COPILOT_RUNTIME_URL</code> — a self-hosted CopilotKit runtime base URL
        </li>
      </ul>
      <p style={{ marginTop: '0.75rem', marginBottom: 0 }}>
        The <strong>Metrics</strong> and <strong>Dashboards</strong> tabs do not depend on
        CopilotKit and remain fully functional.
      </p>
    </div>
  </div>
);

interface AppProps {
  /**
   * Whether a CopilotKit provider is present. main.tsx passes false when no
   * publicApiKey/runtimeUrl was configured at build time.
   */
  chatEnabled?: boolean;
}

const App: React.FC<AppProps> = ({ chatEnabled = true }) => {
  const [activeView, setActiveView] = useState<ViewType>('chat');
  const [summary, setSummary] = useState<OpsSummary | null>(null);
  const [summaryError, setSummaryError] = useState<string | null>(null);
  const [intentMessage, setIntentMessage] = useState<string | null>(null);
  const [busyIntent, setBusyIntent] = useState<string | null>(null);
  const [workflow, setWorkflow] = useState<AgentWorkflow>('alert-triage');
  const [role, setRole] = useState<AgentRole>('operator');
  const [summaryTick, setSummaryTick] = useState(0);

  const runtimeConfig = useMemo(() => getRuntimeConfig(), []);
  const {
    events,
    latestEnvelope,
    connectionStatus,
    retryCount,
    lastError,
    surfaceError,
    sessionId,
    appendEvents,
    replayLatest,
    reconnect,
  } = useAgUiStream({ workflow, role });

  // Register CopilotKit Actions
  {
    /* CopilotKit actions are registered by <CopilotActions/>, mounted by main.tsx
      only when a CopilotKit provider is available. See the note on that component. */
  }

  useEffect(() => {
    let active = true;

    const fetchSummary = async () => {
      try {
        const response = await fetchWithRetry(buildApiUrl('/api/ops/summary'), undefined, {
          retries: 2,
        });
        const data = (await response.json()) as OpsSummary;
        if (active) {
          setSummary(data);
          setSummaryError(null);
        }
      } catch (error) {
        if (active) {
          setSummaryError(error instanceof Error ? error.message : 'Failed to load summary');
        }
      }
    };

    void fetchSummary();
    const interval = window.setInterval(() => {
      void fetchSummary();
    }, 15000);

    return () => {
      active = false;
      window.clearInterval(interval);
    };
  }, [summaryTick]);

  const refreshSummary = useCallback(() => {
    setSummaryTick((current) => current + 1);
  }, []);

  const statusClass =
    summary?.status === 'healthy'
      ? 'healthy'
      : summary?.status === 'degraded'
        ? 'warning'
        : 'alert';

  const statusText =
    summary?.status === 'healthy'
      ? 'Healthy'
      : summary?.status === 'degraded'
        ? 'Degraded'
        : 'Unavailable';

  const handleA2UiAction = async (action: A2UiAction) => {
    if (action.confirm) {
      const confirmed = window.confirm(`Run action: ${action.label}?`);
      if (!confirmed) {
        return;
      }
    }

    try {
      setBusyIntent(action.intent);
      setIntentMessage(null);
      const response = await fetchWithRetry(
        buildApiUrl('/api/agent/intent'),
        {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({
            intent: action.intent,
            sessionId,
            workflow,
            role,
            context: { summary: summary ?? undefined },
          }),
        },
        { retries: 2 }
      );

      const result = (await response.json()) as {
        success: boolean;
        message?: string;
        envelope?: A2UiEnvelope;
        events?: AgUiEvent[];
        error?: string;
      };

      if (!response.ok || !result.success) {
        throw new Error(result.error || result.message || 'Intent execution failed');
      }

      if (result.events) {
        appendEvents(result.events);
      }
      if (result.envelope?.workflow) {
        setWorkflow(result.envelope.workflow);
      }
      if (result.envelope?.role) {
        setRole(result.envelope.role);
      }
      setIntentMessage(result.message || 'Intent completed.');
    } catch (error) {
      setIntentMessage(error instanceof Error ? error.message : 'Intent execution failed');
    } finally {
      setBusyIntent(null);
    }
  };

  return (
    <div className="app-container">
      <nav className="app-navbar">
        <div className="navbar-content">
          <h1 className="app-title">
            <span className="title-icon">⚙️</span>
            Operations Assistant
          </h1>
          <div className="nav-links">
            <button
              className={`nav-link ${activeView === 'chat' ? 'active' : ''}`}
              onClick={() => setActiveView('chat')}
              aria-label="Chat View"
            >
              <span className="nav-icon">💬</span>
              Chat
            </button>
            <button
              className={`nav-link ${activeView === 'metrics' ? 'active' : ''}`}
              onClick={() => setActiveView('metrics')}
              aria-label="Metrics View"
            >
              <span className="nav-icon">📊</span>
              Metrics
            </button>
            <button
              className={`nav-link ${activeView === 'dashboards' ? 'active' : ''}`}
              onClick={() => setActiveView('dashboards')}
              aria-label="Grafana Dashboards"
            >
              <span className="nav-icon">📈</span>
              Dashboards
            </button>
            <button
              className={`nav-link ${activeView === 'health' ? 'active' : ''}`}
              onClick={() => setActiveView('health')}
              aria-label="System Health"
            >
              <span className="nav-icon">🩺</span>
              Health
            </button>
          </div>
        </div>
      </nav>

      <div className="app-main">
        <div className="view-container">
          {activeView === 'chat' && (
            <div className="view-content chat-view">
              <div className="chat-header">
                <h2>AI Operations Assistant</h2>
                <p>Ask questions about your metrics, dashboards, and system health</p>
              </div>
              {chatEnabled ? (
                <div className="chat-container">
                  <Suspense fallback={null}>
                    <CopilotChat
                      instructions="You are an expert network operations assistant. Help users monitor and analyze their infrastructure using real-time metrics from Prometheus and Grafana dashboards. Provide actionable insights and recommendations for system optimization."
                      labels={{
                        initial: "Hi! I'm your operations assistant. How can I help you today?",
                        placeholder: 'Ask about metrics, dashboards, or system health...',
                      }}
                    />
                  </Suspense>
                </div>
              ) : (
                <ChatUnavailable />
              )}
              <AgentWorkflowSurface
                envelope={latestEnvelope}
                surfaceError={surfaceError}
                busyIntent={busyIntent}
                intentMessage={intentMessage}
                connectionStatus={connectionStatus}
                retryCount={retryCount}
                lastError={lastError}
                workflow={workflow}
                role={role}
                events={events}
                onAction={handleA2UiAction}
                onWorkflowChange={setWorkflow}
                onRoleChange={setRole}
                onReconnect={reconnect}
                onReplayLatest={replayLatest}
              />
            </div>
          )}

          {activeView === 'metrics' && (
            <div className="view-content metrics-view-wrapper">
              <MetricsView wsUrl={runtimeConfig.wsUrl} pollInterval={5000} />
            </div>
          )}

          {activeView === 'dashboards' && (
            <div className="view-content dashboards-view-wrapper">
              <GrafanaDashboardView apiUrl={buildApiUrl('/api/grafana')} />
            </div>
          )}

          {activeView === 'health' && (
            <div className="view-content health-view-wrapper">
              <HealthStatus />
            </div>
          )}
        </div>

        <aside className="app-sidebar">
          <div className="sidebar-panel">
            <h3>Quick Stats</h3>
            <div className="stats-grid">
              <div className="stat-item">
                <span className="stat-label">Status</span>
                <span className={`stat-value ${statusClass}`}>● {statusText}</span>
              </div>
              <div className="stat-item">
                <span className="stat-label">Uptime</span>
                <span className="stat-value">
                  {summary ? `${summary.uptimePercent.toFixed(2)}%` : 'Loading...'}
                </span>
              </div>
              <div className="stat-item">
                <span className="stat-label">Alerts</span>
                <span className={`stat-value ${summary?.activeAlerts ? 'alert' : 'healthy'}`}>
                  {summary ? `${summary.activeAlerts} Active` : 'Loading...'}
                </span>
              </div>
            </div>
            {summaryError && (
              <>
                <p className="panel-error">Summary sync error: {summaryError}</p>
                <button type="button" className="secondary-button" onClick={refreshSummary}>
                  Retry summary
                </button>
              </>
            )}
          </div>

          <div className="sidebar-panel">
            <h3>Recent Actions</h3>
            <ul className="action-history">
              {(summary?.recentActions || ['Loading recent actions...']).map((action, index) => (
                <li key={`${index}-${action}`}>{action}</li>
              ))}
            </ul>
          </div>

          <div className="sidebar-panel fl-intelligence-panel">
            <h3>Federated Intelligence</h3>
            {summary?.federatedIntelligence ? (
              <div className="fl-intelligence-grid">
                <div className="stat-item">
                  <span className="stat-label">Round</span>
                  <span className="stat-value">{summary.federatedIntelligence.roundId}</span>
                </div>
                <div className="stat-item">
                  <span className="stat-label">Phase</span>
                  <span className="stat-value">{summary.federatedIntelligence.phase}</span>
                </div>
                <div className="stat-item">
                  <span className="stat-label">Model Confidence</span>
                  <span className="stat-value healthy">
                    {(summary.federatedIntelligence.modelConfidence * 100).toFixed(1)}%
                  </span>
                </div>
                <div className="stat-item">
                  <span className="stat-label">Drift Score</span>
                  <span
                    className={`stat-value ${summary.federatedIntelligence.driftScore > 0.2 ? 'warning' : 'healthy'}`}
                  >
                    {(summary.federatedIntelligence.driftScore * 100).toFixed(1)}%
                  </span>
                </div>
                <div className="stat-item">
                  <span className="stat-label">Contributors</span>
                  <span className="stat-value">
                    {summary.federatedIntelligence.topContributors.length}
                  </span>
                </div>
                <div className="stat-item">
                  <span className="stat-label">Anomalies</span>
                  <span
                    className={`stat-value ${summary.federatedIntelligence.anomalies.length ? 'warning' : 'healthy'}`}
                  >
                    {summary.federatedIntelligence.anomalies.length}
                  </span>
                </div>
              </div>
            ) : (
              <p className="panel-error">Federated intelligence summary unavailable.</p>
            )}

            {summary?.federatedIntelligence && (
              <>
                <div className="fl-intelligence-callout">
                  <strong>Recommended action:</strong>
                  <p>{summary.federatedIntelligence.recommendedAction}</p>
                </div>
                <div className="fl-intelligence-reasoning">
                  <strong>Reasoning trail</strong>
                  <ul>
                    {summary.federatedIntelligence.reasoningTrail.map((step) => (
                      <li key={step}>{step}</li>
                    ))}
                  </ul>
                </div>
              </>
            )}
            {summary?.federatedIntelligence?.anomalies?.length ? (
              <div className="fl-anomalies-list">
                <strong>Anomalies</strong>
                <ul>
                  {summary.federatedIntelligence.anomalies.map((a) => (
                    <li key={a.nodeId} className="anomaly-item">
                      <div className="anomaly-meta">
                        <span className={`anomaly-severity ${a.severity}`}>{a.severity}</span>
                        <span className="anomaly-id">{a.nodeId}</span>
                        <span className="anomaly-score">{(a.score * 100).toFixed(1)}%</span>
                      </div>
                      <div className="anomaly-actions">
                        <button
                          onClick={async () => {
                            try {
                              const resp = await fetch(buildApiUrl('/api/fl/anomalies/ack'), {
                                method: 'POST',
                                headers: { 'Content-Type': 'application/json' },
                                body: JSON.stringify({ nodeId: a.nodeId }),
                              });
                              if (!resp.ok) throw new Error('Ack failed');
                              alert(`Anomaly ${a.nodeId} acknowledged`);
                            } catch (err) {
                              alert(err instanceof Error ? err.message : 'Failed');
                            }
                          }}
                        >
                          Acknowledge
                        </button>
                      </div>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </div>

          <div className="sidebar-panel help">
            <h3>Help & Docs</h3>
            <p>Use the chat to ask questions about:</p>
            <ul className="help-topics">
              <li>Real-time metrics</li>
              <li>Federated round intelligence</li>
              <li>Dashboard analysis</li>
              <li>Alert management</li>
            </ul>
          </div>
        </aside>
      </div>

      <footer className="app-footer">
        <div className="footer-content">
          <span>Operations Assistant powered by CopilotKit</span>
          <span className="version">v1.1.0</span>
        </div>
      </footer>
    </div>
  );
};

export default App;
