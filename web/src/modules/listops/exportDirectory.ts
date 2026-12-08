// Shared by the 导出目录 dialog and the home-page module: the user's exported files and quota.
import { api } from '../../api'

export type ExportFile = {
  id: string
  filename: string
  description: string
  size: number
  created_at: string
}
export type Directory = { files: ExportFile[]; quota: number; used: number }

export const fetchExportDirectory = () => api<Directory>('/a/exports')

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(2)} KB`
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`
}

export function formatTime(value: string): string {
  const d = new Date(value)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())},${pad(d.getHours())}:${pad(d.getMinutes())}`
}
