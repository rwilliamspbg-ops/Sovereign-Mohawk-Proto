import React from 'react';
import { CartesianGrid, Legend, Line, LineChart, Tooltip, XAxis, YAxis } from 'recharts';
import { isA2UiAction, isA2UiComponent, isA2UiEnvelope } from '../lib/a2ui';
import type { A2UiAction, A2UiComponent, A2UiEnvelope } from '../types/protocol';

interface A2UIRendererProps {
  envelope: A2UiEnvelope | null;
  busyIntent?: string | null;
  onAction: (action: A2UiAction) => void;
  error?: string | null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function ComponentFallback({ component }: { component: A2UiComponent }) {
  return (
    <div className="a2ui-block a2ui-fallback" role="alert">
      <strong>Unsupported component: {component.kind}</strong>
      <p>
        The payload for “{component.id}” is missing required fields or uses an unsupported shape.
      </p>
    </div>
  );
}

function SurfaceFallback({ error }: { error?: string | null }) {
  return (
    <div className="a2ui-surface a2ui-fallback-surface" role="alert">
      <strong>Agent surface unavailable</strong>
      <p>{error ?? 'Waiting for the agent to publish a valid surface.'}</p>
    </div>
  );
}

function renderText(component: A2UiComponent) {
  const title = component.props.title;
  const body = component.props.body;

  if (typeof title !== 'string' && typeof body !== 'string') {
    return <ComponentFallback component={component} />;
  }

  return (
    <div className="a2ui-block a2ui-text">
      <h4>{String(title ?? 'Untitled')}</h4>
      <p>{String(body ?? '')}</p>
    </div>
  );
}

function renderMetric(component: A2UiComponent) {
  const label = component.props.label;
  const value = component.props.value;

  if (typeof label !== 'string' || (typeof value !== 'number' && typeof value !== 'string')) {
    return <ComponentFallback component={component} />;
  }

  return (
    <div className="a2ui-block a2ui-metric">
      <span className="a2ui-metric-label">{label}</span>
      <strong className="a2ui-metric-value">{String(value)}</strong>
    </div>
  );
}

function renderTable(component: A2UiComponent) {
  const columns = component.props.columns;
  const rows = component.props.rows;

  if (
    !Array.isArray(columns) ||
    !columns.every((column) => typeof column === 'string') ||
    !Array.isArray(rows) ||
    !rows.every(isRecord)
  ) {
    return <ComponentFallback component={component} />;
  }

  const columnsList = columns as string[];
  const rowsList = rows as Array<Record<string, unknown>>;

  return (
    <div className="a2ui-block a2ui-table-wrap">
      <table className="a2ui-table">
        <thead>
          <tr>
            {columnsList.map((column) => (
              <th key={column}>{column}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rowsList.map((row, rowIndex) => (
            <tr key={`${component.id}-row-${rowIndex}`}>
              {columnsList.map((column) => (
                <td key={`${component.id}-${rowIndex}-${column}`}>{String(row[column] ?? '-')}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function renderChart(component: A2UiComponent) {
  const data = component.props.data;
  const xKey = component.props.xKey;
  const series = component.props.series;

  if (
    !Array.isArray(data) ||
    !data.every(isRecord) ||
    typeof xKey !== 'string' ||
    !Array.isArray(series) ||
    !series.every(
      (item) =>
        isRecord(item) &&
        typeof item.key === 'string' &&
        typeof item.name === 'string' &&
        typeof item.color === 'string'
    )
  ) {
    return <ComponentFallback component={component} />;
  }

  const width = typeof component.props.width === 'number' ? component.props.width : 320;
  const height = typeof component.props.height === 'number' ? component.props.height : 180;

  return (
    <div className="a2ui-block a2ui-chart">
      <LineChart
        width={width}
        height={height}
        data={data as Array<Record<string, unknown>>}
        margin={{ top: 8, right: 16, left: 0, bottom: 0 }}
      >
        <CartesianGrid strokeDasharray="3 3" />
        <XAxis dataKey={xKey} tick={{ fontSize: 11 }} />
        <YAxis tick={{ fontSize: 11 }} />
        <Tooltip />
        <Legend />
        {series.map((item) => (
          <Line
            key={String(item.key)}
            type="monotone"
            dataKey={String(item.key)}
            name={String(item.name)}
            stroke={String(item.color)}
            strokeWidth={2}
            dot={false}
          />
        ))}
      </LineChart>
    </div>
  );
}

function renderForm(
  component: A2UiComponent,
  busyIntent: string | null,
  onAction: (action: A2UiAction) => void
) {
  const steps = component.props.steps;
  const approvals = component.props.approvals;
  const actions = Array.isArray(component.props.actions)
    ? component.props.actions.filter(isA2UiAction)
    : [];

  if (
    !Array.isArray(steps) ||
    steps.length === 0 ||
    !steps.every((step) => isRecord(step) && typeof step.label === 'string')
  ) {
    return <ComponentFallback component={component} />;
  }

  const stepsList = steps as Array<Record<string, unknown>>;
  const readOnly = component.props.readOnly === true;

  return (
    <div className="a2ui-block a2ui-form">
      <h4>{String(component.props.title ?? 'Runbook')}</h4>
      {readOnly && (
        <p className="a2ui-readonly">Read-only view: approvals are disabled for this role.</p>
      )}
      <ol className="a2ui-steps">
        {stepsList.map((step, index) => {
          const status = typeof step.status === 'string' ? step.status : 'pending';
          return (
            <li
              key={typeof step.id === 'string' ? step.id : `step-${index}`}
              className={`a2ui-step a2ui-step-${status}`}
            >
              <span className="a2ui-step-index">{index + 1}</span>
              <span className="a2ui-step-label">{String(step.label)}</span>
              <span className="a2ui-step-status">{status}</span>
            </li>
          );
        })}
      </ol>

      {Array.isArray(approvals) && approvals.length > 0 && (
        <div className="a2ui-approvals">
          <strong>Approvals</strong>
          <ul>
            {approvals.map((approval, index) => {
              if (!isRecord(approval)) {
                return <li key={`approval-${index}`}>Invalid approval</li>;
              }
              const status = typeof approval.status === 'string' ? approval.status : 'pending';
              return (
                <li
                  key={typeof approval.id === 'string' ? approval.id : `approval-${index}`}
                  className={`a2ui-approval a2ui-approval-${status}`}
                >
                  <span>{String(approval.label ?? `Approval ${index + 1}`)}</span>
                  <span className="a2ui-approval-status">{status}</span>
                </li>
              );
            })}
          </ul>
        </div>
      )}

      {actions.length > 0 ? (
        <div className="a2ui-actions a2ui-form-actions">
          {actions.map((action) => (
            <button
              key={action.id}
              className="a2ui-action-button"
              disabled={busyIntent !== null}
              onClick={() => onAction(action)}
            >
              {busyIntent === action.intent ? 'Working...' : action.label}
            </button>
          ))}
        </div>
      ) : (
        <p className="a2ui-readonly">
          {readOnly
            ? 'No actions are available in read-only mode.'
            : 'No actions are available for this step.'}
        </p>
      )}
    </div>
  );
}

function renderTimeline(component: A2UiComponent) {
  const items = component.props.items;

  if (
    !Array.isArray(items) ||
    !items.every((item) => isRecord(item) && typeof item.title === 'string')
  ) {
    return <ComponentFallback component={component} />;
  }

  const itemsList = items as Array<Record<string, unknown>>;

  return (
    <div className="a2ui-block a2ui-timeline">
      <h4>{String(component.props.title ?? 'Incident Timeline')}</h4>
      <ol className="a2ui-timeline-list">
        {itemsList.map((item, index) => {
          const severity = typeof item.severity === 'string' ? item.severity : 'info';
          const status = typeof item.status === 'string' ? item.status : '';
          return (
            <li
              key={typeof item.id === 'string' ? item.id : `timeline-${index}`}
              className={`a2ui-timeline-item severity-${severity}`}
            >
              <span className="a2ui-timeline-time">{String(item.time ?? '')}</span>
              <div className="a2ui-timeline-body">
                <strong>{String(item.title)}</strong>
                {typeof item.description === 'string' && item.description ? (
                  <p>{item.description}</p>
                ) : null}
                {status ? <span className="a2ui-timeline-status">{status}</span> : null}
              </div>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function renderButton(
  component: A2UiComponent,
  busyIntent: string | null,
  onAction: (action: A2UiAction) => void
) {
  const label = component.props.label;
  const intent = component.props.intent;

  if (typeof label !== 'string' || typeof intent !== 'string') {
    return <ComponentFallback component={component} />;
  }

  const action: A2UiAction = {
    id: typeof component.props.id === 'string' ? component.props.id : component.id,
    label,
    intent,
    confirm: component.props.confirm === true,
  };

  return (
    <button
      type="button"
      className="a2ui-action-button"
      disabled={busyIntent !== null}
      onClick={() => onAction(action)}
    >
      {busyIntent === intent ? 'Working...' : label}
    </button>
  );
}

function renderComponent(
  component: A2UiComponent,
  busyIntent: string | null,
  onAction: (action: A2UiAction) => void
) {
  switch (component.kind) {
    case 'text':
      return renderText(component);
    case 'metric':
      return renderMetric(component);
    case 'table':
      return renderTable(component);
    case 'chart':
      return renderChart(component);
    case 'form':
      return renderForm(component, busyIntent, onAction);
    case 'timeline':
      return renderTimeline(component);
    case 'button':
      return renderButton(component, busyIntent, onAction);
    default:
      return <ComponentFallback component={component} />;
  }
}

const A2UIRenderer: React.FC<A2UIRendererProps> = ({ envelope, busyIntent, onAction, error }) => {
  const resolvedBusyIntent = busyIntent ?? null;

  if (error) {
    return <SurfaceFallback error={error} />;
  }

  if (!envelope || !isA2UiEnvelope(envelope)) {
    return <SurfaceFallback />;
  }

  return (
    <section className="a2ui-surface" aria-label="Agent workflow surface">
      <div className={`a2ui-layout a2ui-layout-${envelope.layout.type}`}>
        {envelope.layout.components.map((component) => (
          <div key={component.id} className="a2ui-component-slot">
            {isA2UiComponent(component) ? (
              renderComponent(component, resolvedBusyIntent, onAction)
            ) : (
              <ComponentFallback component={component} />
            )}
          </div>
        ))}
      </div>
      {envelope.actions && envelope.actions.length > 0 && (
        <div className="a2ui-actions">
          {envelope.actions.map((action) => (
            <button
              key={action.id}
              type="button"
              className="a2ui-action-button"
              disabled={resolvedBusyIntent !== null}
              onClick={() => onAction(action)}
            >
              {resolvedBusyIntent === action.intent ? 'Working...' : action.label}
            </button>
          ))}
        </div>
      )}
    </section>
  );
};

export default A2UIRenderer;
