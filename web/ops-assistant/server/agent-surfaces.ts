import {
  AGENT_ROLES,
  AGENT_WORKFLOWS,
  A2UiAction,
  A2UiComponent,
  A2UiEnvelope,
  AgUiEvent,
  AgentRole,
  AgentWorkflow,
  A2UiEnvelopeSchema,
} from './protocol/types.js';

export interface AgentSurfaceContext {
  summary?: {
    status?: string;
    uptimePercent?: number;
    activeAlerts?: number;
    errorBudgetBurnRate?: number;
    impactedServices?: string[];
    recentActions?: string[];
  };
  metrics?: {
    cpuUsage?: number;
    memoryUsage?: number;
    networkLatency?: number;
    requestRate?: number;
    errorRate?: number;
    history?: Array<Record<string, number | string>>;
    services?: Array<Record<string, unknown>>;
  };
  runbook?: {
    steps?: Array<{
      id: string;
      label: string;
      description?: string;
      status?: 'pending' | 'active' | 'complete' | 'blocked';
    }>;
    approvals?: Array<{
      id: string;
      label: string;
      required?: boolean;
      status?: 'pending' | 'approved' | 'rejected';
    }>;
    step?: number;
    status?: 'pending' | 'active' | 'complete' | 'aborted';
  };
  timeline?: Array<{
    id: string;
    time: string;
    severity?: string;
    title: string;
    description?: string;
    status?: string;
  }>;
  runbookStep?: number;
}

export const DEFAULT_RUNBOOK_STEPS = [
  { id: 'confirm-impact', label: 'Confirm impact and blast radius' },
  { id: 'check-latency', label: 'Check latency and dependency health' },
  { id: 'mitigate', label: 'Apply mitigation or roll back' },
  { id: 'verify-recovery', label: 'Verify recovery and close the incident' },
];

export const DEFAULT_RUNBOOK_APPROVALS = [
  { id: 'approve-mitigation', label: 'Approve mitigation change', required: true },
  { id: 'approve-verification', label: 'Approve verification and closure', required: true },
];

const DEFAULT_SERVICES = [
  { service: 'api-gateway', status: 'degraded', suggestedAction: 'Inspect gateway latency panel' },
  {
    service: 'orders-service',
    status: 'degraded',
    suggestedAction: 'Open runbook and check dependencies',
  },
  {
    service: 'postgres-primary',
    status: 'degraded',
    suggestedAction: 'Check connection pool and replication',
  },
];

const DEFAULT_CHART_DATA: Array<Record<string, number | string>> = Array.from(
  { length: 12 },
  (_, index) => ({
    time: `${String(index).padStart(2, '0')}:00`,
    cpu: 38 + ((index * 7) % 28),
    memory: 54 + ((index * 5) % 22),
    latency: 42 + ((index * 11) % 64),
  })
);

const DEFAULT_TIMELINE: Array<{
  id: string;
  time: string;
  severity: string;
  title: string;
  description: string;
  status: string;
}> = [
  {
    id: 'timeline-1',
    time: '-18m',
    severity: 'warning',
    title: 'Elevated 5xx rate on orders-service',
    description: 'Error rate crossed the 2% burn threshold during the peak window.',
    status: 'investigating',
  },
  {
    id: 'timeline-2',
    time: '-12m',
    severity: 'critical',
    title: 'Database connection saturation',
    description: 'Postgres primary connection pool reached 95% utilization.',
    status: 'mitigating',
  },
  {
    id: 'timeline-3',
    time: '-4m',
    severity: 'info',
    title: 'Runbook step approved',
    description: 'Operator approved the connection-pool mitigation step.',
    status: 'complete',
  },
  {
    id: 'timeline-4',
    time: '-1m',
    severity: 'info',
    title: 'Error rate trending down',
    description: '5xx rate is falling toward the target budget.',
    status: 'monitoring',
  },
];

const MUTATING_INTENTS = new Set([
  'alerts.acknowledge',
  'runbook.start',
  'runbook.approve',
  'runbook.abort',
]);

const WORKFLOW_LABELS: Record<AgentWorkflow, string> = {
  'alert-triage': 'alert triage',
  'metric-drilldown': 'metric drill-down',
  runbook: 'runbook',
  'incident-timeline': 'incident timeline',
};

function isMutating(intent: string): boolean {
  return MUTATING_INTENTS.has(intent);
}

function textComponent(id: string, title: string, body: string): A2UiComponent {
  return { id, kind: 'text', props: { title, body } };
}

function metricComponent(
  id: string,
  label: string,
  value: number | string,
  trend: 'up' | 'down' | 'flat',
  severity: 'healthy' | 'warning' | 'critical' | 'info'
): A2UiComponent {
  return { id, kind: 'metric', props: { label, value, trend, severity } };
}

function tableComponent(
  id: string,
  columns: string[],
  rows: Array<Record<string, unknown>>
): A2UiComponent {
  return { id, kind: 'table', props: { columns, rows } };
}

function chartComponent(
  id: string,
  data: Array<Record<string, number | string>>,
  xKey: string,
  series: Array<{ key: string; name: string; color: string }>,
  width: number,
  height: number
): A2UiComponent {
  return { id, kind: 'chart', props: { data, xKey, series, width, height } };
}

function formComponent(id: string, props: Record<string, unknown>): A2UiComponent {
  return { id, kind: 'form', props };
}

function timelineComponent(id: string, items: AgentSurfaceContext['timeline']): A2UiComponent {
  return { id, kind: 'timeline', props: { items: items ?? DEFAULT_TIMELINE } };
}

function buildRunbookSurface(params: {
  role: AgentRole;
  runbookStep: number;
  runbook: NonNullable<AgentSurfaceContext['runbook']>;
  components: A2UiComponent[];
  addAction: (action: A2UiAction) => void;
}): void {
  const { role, runbookStep, runbook, components, addAction } = params;
  const steps = runbook.steps ?? DEFAULT_RUNBOOK_STEPS;
  const approvals = runbook.approvals ?? DEFAULT_RUNBOOK_APPROVALS;
  const step = Math.max(-1, Math.min(runbookStep, steps.length));
  const complete = step >= steps.length;
  const aborted = step < 0;

  const stepStatuses = steps.map((_, index) => {
    if (aborted) return 'blocked' as const;
    if (index < step) return 'complete' as const;
    if (index === step) return 'active' as const;
    return 'pending' as const;
  });

  const approvalStatuses = approvals.map((_, index) => {
    if (aborted) return 'rejected' as const;
    if (index < step) return 'approved' as const;
    return 'pending' as const;
  });

  const formActions: A2UiAction[] = [];
  if (role === 'operator') {
    if (aborted) {
      formActions.push({
        id: 'restart-runbook',
        label: 'Restart Runbook',
        intent: 'runbook.start',
      });
    } else if (!complete) {
      formActions.push({
        id: 'approve-runbook',
        label: 'Approve Step',
        intent: 'runbook.approve',
        confirm: true,
      });
      formActions.push({
        id: 'abort-runbook',
        label: 'Abort Runbook',
        intent: 'runbook.abort',
        confirm: true,
      });
    }
  }

  const title = complete ? 'Runbook Complete' : aborted ? 'Runbook Aborted' : 'Runbook In Progress';

  const body = complete
    ? 'All runbook steps and required approvals are complete. Review the timeline before closing the incident.'
    : aborted
      ? 'The runbook was aborted and no changes were applied. Restart it to begin again.'
      : `Step ${Math.min(step + 1, steps.length)} of ${steps.length} is active. Approve the current step or abort when the incident is contained.`;

  components.push(textComponent('runbook-status', title, body));
  components.push(
    formComponent('runbook-stepper', {
      title,
      readOnly: role !== 'operator',
      steps: steps.map((item, index) => ({ ...item, status: stepStatuses[index] })),
      approvals: approvals.map((item, index) => ({
        ...item,
        status: approvalStatuses[index],
      })),
      actions: formActions,
    })
  );

  if (role === 'operator') {
    addAction({
      id: 'ack-alerts',
      label: 'Acknowledge Alerts',
      intent: 'alerts.acknowledge',
      confirm: true,
    });
    addAction({ id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' });
  } else {
    addAction({ id: 'show-timeline-envelope', label: 'Show Timeline', intent: 'timeline.show' });
  }
}

export function isAgentWorkflow(value: unknown): value is AgentWorkflow {
  return typeof value === 'string' && (AGENT_WORKFLOWS as readonly string[]).includes(value);
}

export function isAgentRole(value: unknown): value is AgentRole {
  return typeof value === 'string' && (AGENT_ROLES as readonly string[]).includes(value);
}

export function parseAgentWorkflow(value: unknown): AgentWorkflow | undefined {
  return isAgentWorkflow(value) ? value : undefined;
}

export function parseAgentRole(value: unknown): AgentRole | undefined {
  return isAgentRole(value) ? value : undefined;
}

export function buildAgentSurface(params: {
  workflow: AgentWorkflow;
  role: AgentRole;
  context?: AgentSurfaceContext;
}): A2UiEnvelope {
  const { workflow, role, context = {} } = params;
  const summary = context.summary ?? {};
  const metrics = context.metrics ?? {};
  const runbook = context.runbook ?? {};
  const timeline = context.timeline ?? DEFAULT_TIMELINE;
  const runbookStep =
    typeof context.runbookStep === 'number' ? context.runbookStep : (runbook.step ?? 0);

  const components: A2UiComponent[] = [];
  const actions: A2UiAction[] = [];
  const addAction = (action: A2UiAction) => {
    if (role === 'operator' || !isMutating(action.intent)) {
      actions.push(action);
    }
  };

  if (workflow === 'alert-triage') {
    const activeAlerts = summary.activeAlerts ?? 3;
    const burnRate = summary.errorBudgetBurnRate ?? 1.7;
    const services = summary.impactedServices ?? DEFAULT_SERVICES.map((row) => String(row.service));

    components.push(
      textComponent(
        'alert-title',
        'Alert Triage Workflow',
        'Prioritize active alerts, identify blast radius, and execute first response. Operator actions can acknowledge alerts or start the runbook.'
      )
    );
    components.push(
      metricComponent(
        'alert-alerts',
        'Active Alerts',
        activeAlerts,
        'up',
        activeAlerts > 0 ? 'warning' : 'healthy'
      )
    );
    components.push(
      metricComponent(
        'alert-budget',
        'Error Budget Burn',
        burnRate,
        'up',
        burnRate > 2 ? 'critical' : 'warning'
      )
    );
    components.push(
      tableComponent(
        'alert-services',
        ['service', 'status', 'suggestedAction'],
        services.map((service) => ({
          service,
          status: 'degraded',
          suggestedAction: 'Open runbook and inspect latency panel',
        }))
      )
    );

    addAction({
      id: 'ack-alerts',
      label: 'Acknowledge Alerts',
      intent: 'alerts.acknowledge',
      confirm: true,
    });
    addAction({ id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' });
    addAction({
      id: 'open-dashboard',
      label: 'Open Orders Dashboard',
      intent: 'dashboard.open.orders',
    });
    return finalize(workflow, role, components, actions);
  }

  if (workflow === 'metric-drilldown') {
    const history = metrics.history ?? DEFAULT_CHART_DATA;
    const services = (metrics.services ?? DEFAULT_SERVICES) as Array<Record<string, unknown>>;

    components.push(
      textComponent(
        'metric-title',
        'Metric Drill-Down',
        'Inspect service-level resource and latency signals, then drill into the runbook or incident timeline.'
      )
    );
    components.push(
      chartComponent(
        'metric-chart',
        history,
        'time',
        [
          { key: 'cpu', name: 'CPU %', color: '#f59e0b' },
          { key: 'memory', name: 'Memory %', color: '#3b82f6' },
          { key: 'latency', name: 'Latency ms', color: '#10b981' },
        ],
        560,
        240
      )
    );
    components.push(
      tableComponent(
        'metric-services',
        ['service', 'cpu', 'memory', 'latency', 'errorRate'],
        services.map((row) => ({
          service: String(row.service ?? 'unknown'),
          cpu: String(row.cpu ?? '-'),
          memory: String(row.memory ?? '-'),
          latency: String(row.latency ?? '-'),
          errorRate: String(row.errorRate ?? '-'),
        }))
      )
    );

    addAction({ id: 'refresh-metrics', label: 'Refresh Drill-Down', intent: 'metrics.drilldown' });
    addAction({ id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' });
    addAction({ id: 'show-timeline', label: 'Show Timeline', intent: 'timeline.show' });
    return finalize(workflow, role, components, actions);
  }

  if (workflow === 'runbook') {
    buildRunbookSurface({
      role,
      runbookStep,
      runbook,
      components,
      addAction,
    });
    return finalize(workflow, role, components, actions);
  }

  components.push(
    textComponent(
      'timeline-title',
      'Incident Timeline',
      'Review the incident timeline, acknowledge active alerts, or move into the runbook for mitigation.'
    )
  );
  components.push(timelineComponent('incident-timeline', timeline));
  components.push(
    tableComponent(
      'timeline-services',
      ['service', 'status', 'lastSeen'],
      DEFAULT_SERVICES.map((row) => ({
        service: row.service,
        status: row.status,
        lastSeen: '-4m',
      }))
    )
  );

  addAction({
    id: 'ack-alerts',
    label: 'Acknowledge Alerts',
    intent: 'alerts.acknowledge',
    confirm: true,
  });
  addAction({ id: 'open-runbook', label: 'Open Runbook', intent: 'runbook.start' });
  addAction({ id: 'export-timeline', label: 'Export Timeline', intent: 'timeline.export' });
  return finalize(workflow, role, components, actions);
}

function finalize(
  workflow: AgentWorkflow,
  role: AgentRole,
  components: A2UiComponent[],
  actions: A2UiAction[]
): A2UiEnvelope {
  const envelope: A2UiEnvelope = {
    version: '1.0',
    surface: 'main',
    layout: { type: 'stack', components },
    actions,
    workflow,
    role,
  };

  const validated = A2UiEnvelopeSchema.safeParse(envelope);
  if (!validated.success) {
    throw new Error(`Invalid A2UI envelope for ${workflow}/${role}: ${validated.error.message}`);
  }

  return validated.data;
}

function createAgUiEvent(
  kind: AgUiEvent['kind'],
  payload: Record<string, unknown>,
  sessionId?: string,
  runId?: string
): AgUiEvent {
  return {
    version: '1.0',
    eventId: `evt_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`,
    timestamp: new Date().toISOString(),
    sessionId,
    runId,
    kind,
    payload,
  };
}

export function buildInitialAgentEvents(params: {
  workflow: AgentWorkflow;
  role: AgentRole;
  sessionId: string;
  context?: AgentSurfaceContext;
}): AgUiEvent[] {
  const envelope = buildAgentSurface(params);
  const label = WORKFLOW_LABELS[params.workflow];

  return [
    createAgUiEvent(
      'agent.tool.call.started',
      {
        toolName: 'collect_incident_context',
        arguments: { workflow: params.workflow, role: params.role },
      },
      params.sessionId
    ),
    createAgUiEvent(
      'agent.message.delta',
      { text: `Collecting context and preparing the ${label} surface...` },
      params.sessionId
    ),
    createAgUiEvent('agent.ui.replace', { envelope }, params.sessionId),
    createAgUiEvent(
      'agent.tool.call.completed',
      {
        toolName: 'collect_incident_context',
        result: { workflow: params.workflow, role: params.role, surface: 'ready' },
      },
      params.sessionId
    ),
    createAgUiEvent(
      'agent.state.changed',
      { phase: 'surface.ready', workflow: params.workflow, role: params.role },
      params.sessionId
    ),
    createAgUiEvent(
      'agent.message.final',
      { text: `${label} surface ready. Review the components and execute a response action.` },
      params.sessionId
    ),
  ];
}

export interface IntentExecutionResult {
  success: boolean;
  message: string;
  envelope?: A2UiEnvelope;
  events: AgUiEvent[];
  nextRunbookStep?: number;
  status?: number;
  code?: string;
}

function failedIntent(status: number, code: string, message: string): IntentExecutionResult {
  return { success: false, message, events: [], status, code };
}

interface RunIntentParams {
  intent: string;
  nextWorkflow: AgentWorkflow;
  runbookStep: number;
  message: string;
  toolName: string;
  sessionId: string;
  role: AgentRole;
  context: AgentSurfaceContext;
}

function runIntent(params: RunIntentParams): IntentExecutionResult {
  const envelope = buildAgentSurface({
    workflow: params.nextWorkflow,
    role: params.role,
    context: { ...params.context, runbookStep: params.runbookStep },
  });

  const events: AgUiEvent[] = [
    createAgUiEvent(
      'agent.tool.call.started',
      { toolName: params.toolName, intent: params.intent },
      params.sessionId
    ),
    createAgUiEvent('agent.message.delta', { text: params.message }, params.sessionId),
    createAgUiEvent('agent.ui.replace', { envelope }, params.sessionId),
    createAgUiEvent(
      'agent.tool.call.completed',
      {
        toolName: params.toolName,
        result: { workflow: params.nextWorkflow, runbookStep: params.runbookStep },
      },
      params.sessionId
    ),
    createAgUiEvent(
      'agent.state.changed',
      {
        phase: 'intent.completed',
        workflow: params.nextWorkflow,
        runbookStep: params.runbookStep,
      },
      params.sessionId
    ),
    createAgUiEvent('agent.message.final', { text: params.message }, params.sessionId),
  ];

  return {
    success: true,
    message: params.message,
    envelope,
    events,
    nextRunbookStep: params.runbookStep,
  };
}

export function executeAgentIntent(params: {
  intent: string;
  workflow: AgentWorkflow;
  role: AgentRole;
  sessionId: string;
  context?: AgentSurfaceContext;
  runbookStep?: number;
}): IntentExecutionResult {
  // `role` must be the server-authorized role (getServerRole()), never client
  // input; the HTTP route authorizes before calling. `runbookStep` is the
  // server's persisted cursor for the session, not a client-supplied value.
  const step = params.runbookStep ?? 0;
  const context = params.context ?? {};
  const maxStep = DEFAULT_RUNBOOK_STEPS.length;

  if (!Number.isInteger(step) || step < -1 || step > maxStep) {
    return failedIntent(400, 'invalid_runbook_step', `Invalid runbook step: ${step}`);
  }

  switch (params.intent) {
    case 'alerts.acknowledge': {
      if (step < 0) {
        return failedIntent(
          409,
          'runbook_aborted',
          'Cannot acknowledge alerts on an aborted runbook. Restart it first.'
        );
      }
      if (step >= maxStep) {
        return failedIntent(409, 'runbook_complete', 'Runbook is already complete.');
      }
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'runbook',
        runbookStep: step,
        message:
          step === 0
            ? 'Alerts acknowledged. Starting the incident runbook.'
            : `Alerts acknowledged. Runbook resumed at step ${step + 1} of ${maxStep}.`,
        toolName: 'acknowledge_alerts',
        sessionId: params.sessionId,
        role: params.role,
        context: { ...context, runbookStep: step },
      });
    }
    case 'metrics.drilldown':
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'metric-drilldown',
        runbookStep: step,
        message: 'Refreshing the metric drill-down.',
        toolName: 'query_metrics',
        sessionId: params.sessionId,
        role: params.role,
        context,
      });
    case 'runbook.start': {
      if (step > 0 && step < maxStep) {
        return failedIntent(
          409,
          'runbook_active',
          'Runbook is already in progress. Approve or abort it before restarting.'
        );
      }
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'runbook',
        runbookStep: 0,
        message: 'Runbook started. Review the steps and approve when ready.',
        toolName: 'start_runbook',
        sessionId: params.sessionId,
        role: params.role,
        context: { ...context, runbookStep: 0 },
      });
    }
    case 'runbook.approve': {
      if (step < 0) {
        return failedIntent(
          409,
          'runbook_aborted',
          'Cannot approve an aborted runbook. Restart it first.'
        );
      }
      if (step >= maxStep) {
        return failedIntent(409, 'runbook_complete', 'Runbook is already complete.');
      }
      const nextStep = step + 1;
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'runbook',
        runbookStep: nextStep,
        message:
          nextStep >= maxStep
            ? 'Runbook complete. All approvals recorded.'
            : `Step ${nextStep} of ${maxStep} approved.`,
        toolName: 'approve_runbook_step',
        sessionId: params.sessionId,
        role: params.role,
        context: { ...context, runbookStep: nextStep },
      });
    }
    case 'runbook.abort':
      if (step < 0) {
        return failedIntent(409, 'runbook_aborted', 'Runbook is already aborted.');
      }
      if (step >= maxStep) {
        return failedIntent(409, 'runbook_complete', 'Runbook is already complete.');
      }
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'runbook',
        runbookStep: -1,
        message: 'Runbook aborted. No changes were applied.',
        toolName: 'abort_runbook',
        sessionId: params.sessionId,
        role: params.role,
        context: { ...context, runbookStep: -1 },
      });
    case 'timeline.show':
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'incident-timeline',
        runbookStep: step,
        message: 'Loading the incident timeline.',
        toolName: 'load_timeline',
        sessionId: params.sessionId,
        role: params.role,
        context,
      });
    case 'dashboard.open.orders':
      return runIntent({
        intent: params.intent,
        nextWorkflow: 'metric-drilldown',
        runbookStep: step,
        message: 'Opening the orders service dashboard.',
        toolName: 'open_dashboard',
        sessionId: params.sessionId,
        role: params.role,
        context: {
          ...context,
          summary: { ...context.summary, impactedServices: ['orders-service'] },
        },
      });
    default:
      return failedIntent(400, 'unsupported_intent', `Unsupported intent: ${params.intent}`);
  }
}

const runbookProgress = new Map<string, number>();

export function getRunbookStep(sessionId: string): number {
  return runbookProgress.get(sessionId) ?? 0;
}

export function setRunbookStep(sessionId: string, step: number): void {
  runbookProgress.set(sessionId, step);
}
