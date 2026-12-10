import React from 'react';
import type { AgUiEvent } from '../types/protocol';

interface ReplayPanelProps {
  events: AgUiEvent[];
  onReplayLatest: () => void;
}

function summarize(event: AgUiEvent): string {
  const payload = event.payload ?? {};

  if (typeof payload.toolName === 'string') {
    return `${event.kind} · ${payload.toolName}`;
  }
  if (payload.envelope && typeof payload.envelope === 'object') {
    return `${event.kind} · surface`;
  }
  if (typeof payload.text === 'string') {
    return `${event.kind} · ${payload.text.slice(0, 90)}`;
  }
  return event.kind;
}

const ReplayPanel: React.FC<ReplayPanelProps> = ({ events, onReplayLatest }) => {
  const recent = events.slice(-30).reverse();

  return (
    <section className="replay-panel" aria-label="AG-UI event replay">
      <div className="replay-panel-header">
        <div>
          <h4>AG-UI event replay</h4>
          <p>
            {events.length} event{events.length === 1 ? '' : 's'} stored. Showing the latest 30.
          </p>
        </div>
        <button type="button" className="secondary-button" onClick={onReplayLatest}>
          Replay latest surface
        </button>
      </div>
      {recent.length === 0 ? (
        <p className="replay-empty">No events yet.</p>
      ) : (
        <ol className="replay-list">
          {recent.map((event) => (
            <li key={event.eventId} className="replay-item">
              <div className="replay-meta">
                <span className="replay-kind">{event.kind}</span>
                <span className="replay-seq">seq {event.sequence ?? '-'}</span>
                <span className="replay-time">
                  {new Date(event.timestamp).toLocaleTimeString()}
                </span>
              </div>
              <div className="replay-summary">{summarize(event)}</div>
              <code className="replay-id">{event.eventId}</code>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
};

export default ReplayPanel;
