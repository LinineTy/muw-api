/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
// Maps backend system task type constants to i18n source keys. Unknown/future
// types fall back to their raw identifier so the panel never shows blank.
export const SYSTEM_TASK_TYPE_LABEL: Record<string, string> = {
  log_cleanup: 'Log cleanup',
  channel_test: 'Batch channel test',
  model_update: 'Batch upstream model update',
  midjourney_poll: 'Drawing task polling',
  async_task_poll: 'Async task polling',
  linuxdo_trust_refresh: 'LinuxDO trust level refresh',
  credit_score_recover: 'Credit score recovery',
  conversation_record_cleanup: 'Conversation record cleanup',
  credit_marker_analysis: 'Risk marker analysis',
  credit_audit_cleanup: 'Risk audit cleanup',
  credit_score_reset: 'Credit score reset',
  invite_trap_grace: 'Invite trap grace expiry',
  proxy_health: 'Proxy health check',
  account_probe: 'Disabled account probe',
  notify_digest: 'Daily notification digest',
  codex_credential_refresh: 'Codex credential refresh',
  subscription_reset: 'Subscription maintenance',
  coding_plan_auto_control: 'Coding plan auto control',
  proxy_backfill: 'Proxy backfill',
}
