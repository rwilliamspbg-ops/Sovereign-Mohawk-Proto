# CopilotKit Ops Assistant

Minimal AI-powered operations assistant for Sovereign Mohawk, built with CopilotKit.

## Quick Start

### Development

```bash
# Install dependencies
npm install

# Start development server (Vite dev server + Node backend)
npm run dev

# In another terminal, start the Express backend
npm run server

# Visit http://localhost:5173
```

### Production Build

```bash
# Build for production
npm run build

# Start production server
npm start
```

## Architecture

- **Frontend**: React 18 + CopilotKit + Vite
- **Backend**: Express.js + TypeScript
- **Data Source**: Prometheus API

## Environment Variables

```
PROMETHEUS_URL=http://prometheus:9090   # Prometheus API endpoint
GRAFANA_URL=http://grafana:3000         # Grafana API endpoint
GRAFANA_API_TOKEN=admin                 # Grafana API token with dashboard read privileges
CORS_ORIGIN=http://localhost:3000       # Comma-separated browser origins allowed to call the API
CORS_METHODS=GET,POST,OPTIONS           # Allowed CORS methods
PORT=3000                                # Backend port
NODE_ENV=production                      # Environment
OPS_ASSISTANT_ROLE=viewer                 # Server-authoritative role: viewer (default, read-only) or operator (allows acknowledge/runbook intents). The client cannot override this. The bundled docker-compose sets operator to preserve the previous default.
VITE_API_BASE_URL=http://localhost:3000  # Frontend API base URL (optional)
VITE_WS_URL=ws://localhost:3000          # Frontend WebSocket URL (optional)
```

## API Endpoints

### Health Check
```
GET /api/health
```
Returns system health status and Prometheus connectivity.

### Agent Session
```
GET /api/agent/session
```
Returns the server-authoritative role (`viewer` or `operator`) used for A2UI
surfaces and intents. Clients cannot override it; mutating intents require the
server to be configured with `OPS_ASSISTANT_ROLE=operator`.

### Range Query (Prometheus)
```
POST /api/query
Content-Type: application/json

{
  "query": "rate(mohawk:gradient_submit:total[1m])",
  "timeRange": "1h",   // Optional: 15m, 1h, 6h, 24h, 7d (default 1h)
  "step": "1m"         // Optional: query resolution (default 1m)
}
```

### Instant Query (Prometheus)
```
GET /api/query/instant?query=up
```

### Grafana Dashboard
```
GET /api/grafana/dashboards/:uid
```
Returns a Grafana dashboard by UID (for example `v2-10-ops-overview`).

### Operations Summary
```
GET /api/ops/summary
```
Returns a consolidated operational summary (health, round status, and alerts).

## CopilotKit Actions

Registered actions include:

- `queryMetric` — run a PromQL range query
- `explainDashboard` — explain a Grafana dashboard's purpose and key metrics
- `identifyAnomaly` — detect anomalies in a metric series
- `compareMetrics` — compare metric series
- `predictTrend` — trend prediction
- `searchEvents` — search agent/ops events
- `getNetworkTopology` — network topology
- `alertOnCondition` — raise an alert on a condition
- `analyzePerformance` — performance analysis

Call them through the server's `/api/actions` endpoint; the client dispatches by action name.

### explainDashboard
Get explanation of a Grafana dashboard's purpose and key metrics.

```typescript
{
  dashboardName: "v2-10-ops-overview"
}
```

## Dockerfile

Multi-stage build for optimized production images:
- **Build stage**: Compiles TypeScript, builds React frontend
- **Runtime stage**: Minimal Node.js-alpine image with production deps only

```bash
docker build -t ops-assistant:latest .
docker run \
  -e PROMETHEUS_URL=http://prometheus:9090 \
  -e GRAFANA_URL=http://grafana:3000 \
  -p 3000:3000 \
  ops-assistant:latest
```

## Integration with docker-compose

Add to your `docker-compose.yml`:

```yaml
ops-assistant:
  build: ./web/ops-assistant
  container_name: ops-assistant
  ports:
    - "3001:3000"
  environment:
    - PROMETHEUS_URL=http://prometheus:9090
    - GRAFANA_URL=http://grafana:3000
    - GRAFANA_API_TOKEN=${GRAFANA_API_TOKEN}
    - CORS_ORIGIN=http://localhost:3001,http://localhost:5173
    - NODE_ENV=production
  depends_on:
    - prometheus
    - grafana
  networks:
    - mohawk-net
  healthcheck:
    test: ["CMD", "curl", "-f", "http://localhost:3000/api/health"]
    interval: 10s
    timeout: 3s
    retries: 3
```

Then access at: `http://localhost:3001`

If you expose the API from a different browser origin, set `CORS_ORIGIN` to a comma-separated allowlist of exact origins before starting the server.

## Project Structure

```
.
├── server/                      # Express backend
│   ├── index.ts                # Server entry point
│   ├── prometheus-client.ts     # Prometheus API wrapper
│   ├── actions.ts              # CopilotKit action handlers
│   ├── auth-manager.ts         # Session/role auth
│   ├── authz.ts                # Authorization rules
│   ├── agent-surfaces.ts       # A2UI surface definitions
│   ├── agent-event-log.ts      # Agent event log
│   ├── federated-intelligence.ts
│   ├── grafana-client.ts       # Grafana API wrapper
│   ├── prometheus-client.ts    # Prometheus API wrapper
│   ├── semantic-observability.ts
│   ├── websocket-manager.ts
│   ├── mock-federation.ts
│   └── protocol/               # Schemas + TypeScript types
├── client/                      # React frontend
│   ├── main.tsx                # Entry point
│   ├── App.tsx                 # Root component with CopilotKit
│   ├── components/
│   │   ├── ChatInterface.tsx        # Chat UI
│   │   ├── HealthStatus.tsx         # System status
│   │   ├── A2UIRenderer.tsx         # A2UI surface renderer
│   │   ├── AgentWorkflowSurface.tsx # Agent workflow view
│   │   ├── GrafanaDashboardView.tsx # Grafana dashboard view
│   │   ├── MetricsView.tsx          # Metrics view
│   │   └── ReplayPanel.tsx          # Replay panel
│   ├── hooks/ lib/ styles/ types/ __tests__/
│   └── index.css               # Styles
├── index.html                  # Vite entry HTML
├── package.json                # Dependencies
├── tsconfig.json               # TypeScript config
├── vite.config.ts              # Vite config
└── Dockerfile                  # Production build
```

## Key Features

- ✅ Real-time Prometheus data querying
- ✅ Incident analysis and summarization
- ✅ Dashboard explanations
- ✅ CopilotKit AI chat interface
- ✅ System health monitoring
- ✅ Docker containerization
- ✅ TypeScript for type safety
- ✅ Production-optimized build

## Next Steps

1. **More Actions**: Add anomaly detection, alert integration, query suggestions
2. **Visualization**: Sparklines, gauge charts for metrics
3. **History**: Save favorite queries and dashboards
4. **Alerts**: Integration with Grafana alerting
5. **Team**: Multi-user support, role-based access

## License

MIT - Sovereign Mohawk Project
