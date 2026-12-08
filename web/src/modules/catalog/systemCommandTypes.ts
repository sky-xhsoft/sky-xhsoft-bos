export interface CommandAudit {
  at: string
  actor: string
  status: number
  parameters: Record<string, string | number | boolean>
}

export interface Command {
  id: number
  name: string
  label: string
  status: 'available' | 'readonly'
  reason: string
  last?: CommandAudit
}

export interface MetadataRecord {
  table: string
  id: number
}

export const commandStatus = {
  available: { label: '可用', color: 'green' },
  readonly: { label: '仅查看', color: 'arcoblue' },
}

const dateFormat = new Intl.DateTimeFormat('zh-CN', {
  dateStyle: 'short',
  timeStyle: 'medium',
})

export function commandTime(value?: string | null) {
  return value ? dateFormat.format(new Date(value)) : '—'
}

export function commandOutcome(status: number) {
  if (status < 300) return '成功'
  if (status === 403) return '权限拒绝'
  return '失败'
}
