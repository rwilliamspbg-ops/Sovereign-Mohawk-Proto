import type { A2UiAction, A2UiComponent, A2UiEnvelope } from '../types/protocol';

const COMPONENT_KINDS = new Set<A2UiComponent['kind']>([
  'text',
  'metric',
  'table',
  'chart',
  'form',
  'timeline',
  'button',
]);

const SURFACES = new Set<A2UiEnvelope['surface']>(['main', 'sidebar', 'modal', 'mcp-dock']);
const LAYOUT_TYPES = new Set<A2UiEnvelope['layout']['type']>(['stack', 'grid', 'tabs']);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isA2UiAction(value: unknown): value is A2UiAction {
  if (!isRecord(value)) return false;
  return (
    typeof value.id === 'string' &&
    typeof value.label === 'string' &&
    typeof value.intent === 'string' &&
    (value.confirm === undefined || typeof value.confirm === 'boolean')
  );
}

export function isA2UiComponent(value: unknown): value is A2UiComponent {
  if (!isRecord(value)) return false;
  return (
    typeof value.id === 'string' &&
    typeof value.kind === 'string' &&
    COMPONENT_KINDS.has(value.kind as A2UiComponent['kind']) &&
    isRecord(value.props)
  );
}

export function isA2UiEnvelope(value: unknown): value is A2UiEnvelope {
  if (!isRecord(value)) return false;
  if (typeof value.version !== 'string' || !/^1\.\d+$/.test(value.version)) return false;
  if (
    typeof value.surface !== 'string' ||
    !SURFACES.has(value.surface as A2UiEnvelope['surface'])
  ) {
    return false;
  }
  if (!isRecord(value.layout)) return false;
  if (
    typeof value.layout.type !== 'string' ||
    !LAYOUT_TYPES.has(value.layout.type as A2UiEnvelope['layout']['type'])
  ) {
    return false;
  }
  if (!Array.isArray(value.layout.components) || !value.layout.components.every(isA2UiComponent)) {
    return false;
  }
  if (
    value.actions !== undefined &&
    (!Array.isArray(value.actions) || !value.actions.every(isA2UiAction))
  ) {
    return false;
  }
  if (value.workflow !== undefined) {
    const workflows = new Set<string>([
      'alert-triage',
      'metric-drilldown',
      'runbook',
      'incident-timeline',
    ]);
    if (typeof value.workflow !== 'string' || !workflows.has(value.workflow)) return false;
  }
  if (value.role !== undefined) {
    if (value.role !== 'operator' && value.role !== 'viewer') return false;
  }
  return true;
}
