import React, { useCallback, useEffect, useState } from 'react';
import { buildApiUrl } from '../config';
import { fetchWithRetry } from '../lib/retry';
import '../styles/health.css';

interface HealthResponse {
  status: string;
  timestamp?: string;
  uptime?: number;
  wsClients?: number;
  wsSubscriptions?: number;
}

interface OpsSummary {
  status: string;
  uptimePercent?: number;
  activeAlerts?: number;
  recentActions?: string[];
}

const HealthStatus: React.FC = () => {
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [summary, setSummary] = useState<OpsSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [summaryError, setSummaryError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    setSummaryError(null);

    try {
      const [healthResponse, summaryResponse] = await Promise.all([
        fetchWithRetry(buildApiUrl('/api/health'), undefined, { retries: 2 }),
        fetchWithRetry(buildApiUrl('/api/ops/summary'), undefined, { retries: 1 }).catch(
          (err: unknown) => {
            setSummaryError(err instanceof Error ? err.message : 'Ops summary unavailable');
            return null;
          }
        ),
      ]);

      const healthData = (await healthResponse.json()) as HealthResponse;
      setHealth(healthData);

      if (summaryResponse) {
        setSummary((await summaryResponse.json()) as OpsSummary);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load health');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const interval = window.setInterval(() => {
      void load();
    }, 30000);

    return () => window.clearInterval(interval);
  }, [load]);

  if (loading && !health) {
    return <div className="health-loading">Loading health status...</div>;
  }

  const overallStatus = summary?.status ?? health?.status ?? 'unknown';
  const isHealthy = overallStatus === 'healthy';
  const statusLabel = isHealthy
    ? 'Healthy'
    : overallStatus === 'degraded'
      ? 'Degraded'
      : 'Unavailable';

  return (
    <section className="health-panel" aria-label="System health">
      <div className="health-header">
        <h2>System Health</h2>
        <button
          type="button"
          className="secondary-button"
          onClick={() => void load()}
          disabled={loading}
        >
          {loading ? 'Refreshing...' : 'Refresh'}
        </button>
      </div>

      {error && (
        <div className="health-error" role="alert">
          <span>⚠️ {error}</span>
          <button type="button" className="secondary-button" onClick={() => void load()}>
            Retry
          </button>
        </div>
      )}

      {summaryError && <div className="health-note">Ops summary unavailable: {summaryError}</div>}

      <div className="health-grid">
        <div className="health-item">
          <span>API status</span>
          <strong>
            {health ? (health.status === 'healthy' ? 'Healthy' : 'Degraded') : 'Unknown'}
          </strong>
        </div>
        <div className="health-item">
          <span>Uptime</span>
          <strong>{health ? `${Math.round(health.uptime ?? 0)}s` : '—'}</strong>
        </div>
        <div className="health-item">
          <span>WebSocket clients</span>
          <strong>{health?.wsClients ?? '—'}</strong>
        </div>
        <div className="health-item">
          <span>Subscriptions</span>
          <strong>{health?.wsSubscriptions ?? '—'}</strong>
        </div>
        {summary && (
          <>
            <div className="health-item">
              <span>Overall status</span>
              <strong className={isHealthy ? 'healthy' : 'warning'}>{statusLabel}</strong>
            </div>
            <div className="health-item">
              <span>Uptime</span>
              <strong>{summary.uptimePercent?.toFixed(2) ?? '—'}%</strong>
            </div>
            <div className="health-item">
              <span>Active alerts</span>
              <strong>{summary.activeAlerts ?? '—'}</strong>
            </div>
          </>
        )}
      </div>

      {summary?.recentActions && summary.recentActions.length > 0 ? (
        <div className="health-recent">
          <h3>Recent checks</h3>
          <ul>
            {summary.recentActions.map((action, index) => (
              <li key={`${index}-${action}`}>{action}</li>
            ))}
          </ul>
        </div>
      ) : (
        <p className="health-hint">
          Connect Prometheus and Grafana to enable full health and summary checks.
        </p>
      )}
    </section>
  );
};

export default HealthStatus;
