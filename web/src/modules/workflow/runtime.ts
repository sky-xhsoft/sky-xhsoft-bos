import { randomKey } from '../../api/randomKey'
import { api } from '../../api'

export interface Action {
  action: string
  table?: string
  id?: number
  phaseId?: number
  slotId?: number
  targetId?: number
  version: number
  comments?: string
  isOut?: boolean
}
export interface ActionResult {
  documentId: number
  phaseId: number
  status: number
  approval: string
  version: number
  execution: string
  message: string
}
export interface Slot {
  id: number
  sys_user_id: number
  assignee_id?: number
  state: string
  originalName: string
  assigneeName?: string
  actorName?: string
  modifieddate?: string
  comments?: string
  assign_note?: string
}
export interface Phase {
  id: number
  version: number
  name: string
  state: string
  round: number
  createdAt: string
  deadline: string
  lastComments: string
  slots: Slot[]
}
export type WorkflowLabels = Partial<
  Record<'au_state' | 'status' | 'execution', Record<string, string>>
>
export interface Detail {
  labels?: WorkflowLabels
  version?: number
  lifecycle?: Record<string, unknown>
  table: string
  document: Record<string, unknown>
  phaseId: number
  phases: Phase[]
  comments: {
    id: number
    content: string
    originalName: string
    actorName: string
    creationdate: string
  }[]
  execution?: { state: string; message: string; attempts: number }
  canDecide: boolean
  actions: string[]
}
export interface InboxRow {
  id: number
  version: number
  documentId: number
  table: string
  name: string
  process: string
  phase: string
  brief: string
  createdAt: string
  deadline: string
  round: number
  slots: { id: number; original: string; originalId: number; assigneeId?: number }[]
}
export interface Settings {
  isOut: boolean
  targetId: number
  version: number
  users: { id: number; label: string }[]
}
export function workflowLabel(
  labels: WorkflowLabels | undefined,
  role: keyof WorkflowLabels,
  value: unknown,
) {
  return labels?.[role]?.[String(value ?? '')] ?? String(value ?? '—')
}
export const dateLabel = (date: unknown) =>
  date ? new Date(String(date)).toLocaleString('zh-CN', { hour12: false }) : '—'

// Retain the key when retrying an identical request after a transport error.
export function actionClient() {
  let previous = ''
  let key = ''
  return async (body: Action) => {
    const payload = JSON.stringify(body)
    if (payload !== previous) {
      previous = payload
      key = randomKey()
    }
    return api<ActionResult>('/d/actions', 'POST', body, { 'Idempotency-Key': key })
  }
}

export function postDocumentCommand(path: string, mapped: boolean, version: unknown) {
  if (mapped)
    return api<{ message: string }>(path, 'POST', undefined, {
      'X-XHSKY-Workflow-Version': String(version),
    })
  return api<{ message: string }>(path, 'POST')
}
