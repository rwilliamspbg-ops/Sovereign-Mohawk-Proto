import axios from 'axios';

const PROMETHEUS_URL = process.env.PROMETHEUS_URL || 'http://prometheus:9090';

export interface PrometheusResponse {
  status: string;
  data?: {
    resultType?: string;
    result?: Array<{
      metric: Record<string, string>;
      value?: [number, string];
      values?: Array<[number, string]>;
    }>;
  };
  error?: string;
}

export async function queryPrometheus(
  query: string,
  time?: number
): Promise<PrometheusResponse> {
  try {
    const params: Record<string, any> = { query };
    if (time) params.time = time;

    const response = await axios.get<PrometheusResponse>(
      `${PROMETHEUS_URL}/api/v1/query`,
      { params }
    );
    return response.data;
  } catch (error) {
    console.error('Prometheus instant query error:', error);
    throw new Error(
      `Failed to query Prometheus: ${error instanceof Error ? error.message : 'Unknown error'}`
    );
  }
}

export async function queryPrometheusRange(
  query: string,
  startTime: number,
  endTime: number,
  step: string = '60s'
): Promise<PrometheusResponse> {
  try {
    const params = {
      query,
      start: startTime,
      end: endTime,
      step
    };

    const response = await axios.get<PrometheusResponse>(
      `${PROMETHEUS_URL}/api/v1/query_range`,
      { params }
    );
    return response.data;
  } catch (error) {
    console.error('Prometheus range query error:', error);
    throw new Error(
      `Failed to query Prometheus range: ${error instanceof Error ? error.message : 'Unknown error'}`
    );
  }
}

export async function queryPrometheusHealth(): Promise<boolean> {
  try {
    const response = await axios.get(`${PROMETHEUS_URL}/-/healthy`, {
      timeout: 5000
    });
    return response.status === 200;
  } catch {
    return false;
  }
}

/**
 * Convert relative time like "30m ago" to Unix timestamp
 */
export function parseRelativeTime(timeStr: string): number {
  if (timeStr === 'now') {
    return Math.floor(Date.now() / 1000);
  }

  const match = timeStr.match(/(\d+)([smhd])\s?(?:ago)?/);
  if (!match) {
    throw new Error(`Invalid time format: ${timeStr}`);
  }

  const value = parseInt(match[1], 10);
  const unit = match[2];
  let seconds = 0;

  switch (unit) {
    case 's':
      seconds = value;
      break;
    case 'm':
      seconds = value * 60;
      break;
    case 'h':
      seconds = value * 3600;
      break;
    case 'd':
      seconds = value * 86400;
      break;
  }

  return Math.floor(Date.now() / 1000) - seconds;
}

// Every expression here is validated against a live Prometheus by
// scripts/check_grafana_dashboards.py -- do not add a query without running it.
// The previous set was 7 for 7 wrong: `rate()` applied to recording rules that are
// already rates, a rule name (`mohawk:gradient_submit:total`) that never existed,
// `increase()` on a metric this build does not emit, and `histogram_quantile()` on
// metrics that are not histograms. Failure counters use `or vector(0)` so a healthy
// stack reports 0 rather than an empty result.
export const KEY_METRICS = {
  roundsReceived: 'max(mohawk_orchestrator_last_round{job="orchestrator"})',
  gradientsAccepted: 'sum(mohawk_orchestrator_gradients_received_total{job="orchestrator"})',
  gradientThroughput: 'sum(increase(mohawk_orchestrator_gradients_received_total{job="orchestrator"}[5m]))',
  attestationSuccessRatio:
    'sum(mohawk_tpm_verifications_total{result="success"}) / clamp_min(sum(mohawk_tpm_verifications_total), 1)',
  attestationFailures: 'sum(mohawk_tpm_verifications_total{result!="success"}) or vector(0)',
  routerRejections: 'sum(rate(mohawk_router_requests_total{result="failure"}[5m])) or vector(0)',
  provenanceRecords: 'max(mohawk_router_provenance_records)',
  servicesUp: 'mohawk:services_up:count',
  nodeAgentsUp: 'mohawk:node_agents_up:count',
  pqcPolicyEnforced: 'mohawk:pqc_policy_enforced:min'
};
