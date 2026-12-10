import { z } from 'zod';

export const AGENT_WORKFLOWS = [
  'alert-triage',
  'metric-drilldown',
  'runbook',
  'incident-timeline',
] as const;

export type AgentWorkflow = (typeof AGENT_WORKFLOWS)[number];

export const AgentWorkflowSchema = z.enum(AGENT_WORKFLOWS);

export const AGENT_ROLES = ['operator', 'viewer'] as const;

export type AgentRole = (typeof AGENT_ROLES)[number];

export const AgentRoleSchema = z.enum(AGENT_ROLES);

export const AgUiEventKindSchema = z.enum([
  'agent.message.delta',
  'agent.message.final',
  'agent.tool.call.started',
  'agent.tool.call.completed',
  'agent.tool.call.failed',
  'agent.ui.patch',
  'agent.ui.replace',
  'agent.state.changed',
]);

export const AgUiEventSchema = z.object({
  version: z.string().regex(/^1\.[0-9]+$/),
  eventId: z.string(),
  timestamp: z.string().datetime(),
  sessionId: z.string().optional(),
  runId: z.string().optional(),
  sequence: z.number().int().optional(),
  kind: AgUiEventKindSchema,
  payload: z.record(z.string(), z.unknown()),
  meta: z.record(z.string(), z.union([z.string(), z.number(), z.boolean(), z.null()])).optional(),
});

const A2UiComponentSchema = z.object({
  id: z.string(),
  kind: z.enum(['text', 'metric', 'table', 'chart', 'form', 'timeline', 'button']),
  props: z.record(z.string(), z.unknown()),
});

const A2UiActionSchema = z.object({
  id: z.string(),
  label: z.string(),
  intent: z.string(),
  confirm: z.boolean().optional(),
});

export const A2UiEnvelopeSchema = z.object({
  version: z.string().regex(/^1\.[0-9]+$/),
  surface: z.enum(['main', 'sidebar', 'modal', 'mcp-dock']),
  layout: z.object({
    type: z.enum(['stack', 'grid', 'tabs']),
    components: z.array(A2UiComponentSchema),
  }),
  actions: z.array(A2UiActionSchema).optional(),
  workflow: AgentWorkflowSchema.optional(),
  role: AgentRoleSchema.optional(),
});

export type AgUiEvent = z.infer<typeof AgUiEventSchema>;
export type A2UiEnvelope = z.infer<typeof A2UiEnvelopeSchema>;
export type A2UiComponent = z.infer<typeof A2UiComponentSchema>;
export type A2UiAction = z.infer<typeof A2UiActionSchema>;
