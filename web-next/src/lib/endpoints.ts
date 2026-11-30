// @muw-owned
import type { SystemStatus } from '@/features/auth/types'

export type RelayEndpointId =
  | 'chat_completions'
  | 'responses'
  | 'anthropic_messages'
  | 'gemini'
  | 'models'
  | 'embeddings'
  | 'audio'
  | 'images'
  | 'rerank'
  | 'misc'

export type RelayEndpoint = {
  id: RelayEndpointId
  /** i18n key（英文原句），同时作为设置页与客户端提示的显示名 */
  label: string
  /** 展示用路径；同一组有多条时逐条列出 */
  paths: string[]
  /** 设置页说明（i18n key） */
  description: string
}

/**
 * 对外 relay 端点分组，id 与 `setting/operation_setting/endpoint_setting.go` 一一对应。
 *
 * /api/status 只下发布尔值，展示用的名字与路径都在这里维护；改 id 时要同时改后端。
 */
export const RELAY_ENDPOINTS: RelayEndpoint[] = [
  {
    id: 'chat_completions',
    label: 'Chat Completions',
    paths: ['POST /v1/chat/completions', 'POST /v1/completions'],
    description:
      'OpenAI-compatible chat completions, used by most chat clients and SDKs.',
  },
  {
    id: 'responses',
    label: 'Responses',
    paths: [
      'POST /v1/responses',
      'POST /v1/responses/compact',
      'GET /v1/responses/{response_id}',
    ],
    description:
      'OpenAI Responses API, including the Codex client and its compaction helper.',
  },
  {
    id: 'anthropic_messages',
    label: 'Anthropic Messages',
    paths: ['POST /v1/messages'],
    description:
      'Anthropic Messages API, used by Claude Code and other Claude clients.',
  },
  {
    id: 'gemini',
    label: 'Gemini',
    paths: [
      'POST /v1beta/models/{model}:{action}',
      'POST /v1/models/{model}:{action}',
    ],
    description: 'Gemini generateContent path and its /v1 alias.',
  },
  {
    id: 'models',
    label: 'Model list',
    paths: ['GET /v1/models', 'GET /v1beta/models'],
    description: 'Model discovery used by clients before the first request.',
  },
  {
    id: 'embeddings',
    label: 'Embeddings',
    paths: ['POST /v1/embeddings'],
    description:
      'Text embeddings, including the Gemini engine embeddings alias.',
  },
  {
    id: 'audio',
    label: 'Audio',
    paths: [
      'POST /v1/audio/transcriptions',
      'POST /v1/audio/translations',
      'POST /v1/audio/speech',
    ],
    description: 'Speech to text, translation and text to speech.',
  },
  {
    id: 'images',
    label: 'Images',
    paths: [
      'POST /v1/images/generations',
      'POST /v1/images/edits',
      'POST /v1/edits',
    ],
    description: 'Image generation and editing.',
  },
  {
    id: 'rerank',
    label: 'Rerank',
    paths: ['POST /v1/rerank'],
    description: 'Rerank models.',
  },
  {
    id: 'misc',
    label: 'Other endpoints',
    paths: [
      'POST /v1/moderations',
      'POST /v1/alpha/search',
      'POST /v1/tools/*',
      'POST /v1/videos',
      'GET /v1/videos/{task_id}',
      'GET /v1/videos/{task_id}/content',
      'GET /v1/realtime',
    ],
    description:
      'Moderations, Codex web search, DeepSeek search and fetch, and realtime voice.',
  },
]

/**
 * 读取 /api/status 下发的 endpoints；没有该字段（旧后端）时按开放处理。
 */
export function endpointAvailability(
  status: SystemStatus | null | undefined
): Record<RelayEndpointId, boolean> {
  const raw = (status?.endpoints ?? status?.data?.endpoints) as
    | Record<string, unknown>
    | undefined
  const result = {} as Record<RelayEndpointId, boolean>
  for (const endpoint of RELAY_ENDPOINTS) {
    const value = raw?.[endpoint.id]
    result[endpoint.id] = typeof value === 'boolean' ? value : true
  }
  return result
}
