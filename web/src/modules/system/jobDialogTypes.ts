export interface JobParameter {
  name: string
  description: string
  type: string
  required: boolean
  default: string | null
}
export interface JobResolution {
  outcome: string
  reason: string
  receipt: string
}
export interface JobRunLog {
  seq: number
  at: string
  level: string
  message: string
}
export interface JobRunRow {
  id: number
  status: string
  message: string
}
