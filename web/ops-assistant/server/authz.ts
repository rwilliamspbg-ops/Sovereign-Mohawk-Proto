import type { AgentRole } from './protocol/types.js';

export const AGENT_MUTATING_INTENTS: ReadonlySet<string> = new Set([
  'alerts.acknowledge',
  'runbook.start',
  'runbook.approve',
  'runbook.abort',
]);

export type AuthorizationResult =
  { ok: true; role: AgentRole } | { ok: false; status: 403; code: 'forbidden'; message: string };

/**
 * Single place where the effective caller role is decided. The role is
 * deployment-wide and comes from the server environment, never from the
 * request body, so a client cannot self-promote by sending role=operator.
 * Defaults to viewer (fail closed) when OPS_ASSISTANT_ROLE is unset/invalid.
 */
export function getServerRole(): AgentRole {
  return process.env.OPS_ASSISTANT_ROLE === 'operator' ? 'operator' : 'viewer';
}

export function authorizeIntent(intent: string, role: AgentRole): AuthorizationResult {
  if (AGENT_MUTATING_INTENTS.has(intent) && role !== 'operator') {
    return {
      ok: false,
      status: 403,
      code: 'forbidden',
      message: 'Operator role is required for this intent.',
    };
  }
  return { ok: true, role };
}
