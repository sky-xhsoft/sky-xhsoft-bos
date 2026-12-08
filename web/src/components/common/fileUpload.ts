import { api, csrfToken } from '../../api'

export interface FileInfo {
  url: string
  filename: string
  size: number
  content_type: string
  kind: 'image' | 'attachment'
}
const metadata = new Map<string, Promise<FileInfo>>()
export const maxAttachmentBytes = 20 << 20
export function safeFileURL(raw: unknown): string {
  const value = String(raw ?? '')
  if (/^\/api\/files\/[0-9a-f]{32}$/.test(value)) return value
  if (
    !/^https?:\/\//i.test(value) ||
    /[\\\s]/.test(value) ||
    [...value].some(
      (c) => c.charCodeAt(0) < 32 || (c.charCodeAt(0) >= 127 && c.charCodeAt(0) <= 159),
    )
  )
    return ''
  try {
    const url = new URL(value)
    return url.hostname && !url.username && !url.password ? value : ''
  } catch {
    return ''
  }
}
export function isUploadedFile(url: string): boolean {
  return /^\/api\/files\/[0-9a-f]{32}$/.test(url)
}
export function fileName(url: string): string {
  try {
    const parsed = new URL(url, window.location.origin)
    return decodeURIComponent(parsed.pathname.split('/').filter(Boolean).pop() || parsed.hostname)
  } catch {
    return '附件'
  }
}
export function fileSize(size?: number): string {
  if (size == null) return ''
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / (1024 * 1024)).toFixed(1)} MB`
}
export function fileType(name: string, contentType?: string): string {
  const types: Record<string, string> = {
    'application/pdf': 'PDF',
    'application/msword': 'DOC',
    'application/vnd.ms-excel': 'XLS',
    'application/vnd.ms-powerpoint': 'PPT',
    'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'DOCX',
    'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'XLSX',
    'application/vnd.openxmlformats-officedocument.presentationml.presentation': 'PPTX',
    'application/zip': 'ZIP',
  }
  if (contentType && types[contentType]) return types[contentType]!

  const ext = name.split('.').pop()?.toUpperCase() ?? ''
  return /^[A-Z0-9]{1,5}$/.test(ext) ? ext : 'FILE'
}
export function uploadedFileInfo(url: string): Promise<FileInfo> {
  if (!metadata.has(url)) {
    const request = api<FileInfo>(url.slice(4) + '?metadata=1').catch((e) => {
      metadata.delete(url)
      throw e
    })
    metadata.set(url, request)
  }
  return metadata.get(url)!
}
export function attachmentError(file: Pick<File, 'type' | 'size'>): string {
  if (file.size > maxAttachmentBytes) return '附件超过 20MB，请缩小后再上传'
  if (file.size === 0) return '附件文件为空'
  if (/html|svg|javascript|executable|x-sh|powershell/.test(file.type))
    return '文件类型不支持：不能上传网页、脚本或可执行文件'
  return '' // The server decides from content, including files with an empty browser MIME.
}
export function uploadAttachment(
  file: File,
  onProgress: (percent: number) => void,
): Promise<FileInfo> {
  const error = attachmentError(file)
  if (error) return Promise.reject(new Error(error))
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/files?kind=attachment')
    xhr.withCredentials = true
    xhr.setRequestHeader('X-XHSKY-CSRF', csrfToken())
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onerror = () => reject(new Error('上传失败：网络错误，请重试'))
    xhr.onload = () => {
      let data: Partial<FileInfo> & { error?: string } = {}
      try {
        data = JSON.parse(xhr.responseText)
      } catch {
        // A proxy may return an HTML error page.
      }
      if (xhr.status >= 200 && xhr.status < 300 && data.url && safeFileURL(data.url)) {
        metadata.set(data.url, Promise.resolve(data as FileInfo))
        resolve(data as FileInfo)
      } else {
        if (xhr.status === 401) window.dispatchEvent(new Event('xhsky-session-expired'))
        reject(
          new Error(
            xhr.status === 413
              ? '附件超过 20MB，请缩小后再上传'
              : data.error || `上传失败：服务端错误（${xhr.status}），请重试`,
          ),
        )
      }
    }
    const form = new FormData()
    form.append('file', file)
    xhr.send(form)
  })
}

/** DOM renderer used by AG Grid; the form uses FileLink with the same metadata. */
export function renderFileLink(value: unknown): HTMLAnchorElement | string {
  const url = safeFileURL(value)
  if (!url) return '—'
  const link = document.createElement('a')
  link.className = 'file-cell-link'
  link.href = url
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  if (isUploadedFile(url)) link.download = ''
  const update = (name: string) => {
    link.textContent = '▤ ' + name
    link.title = name
  }
  update(isUploadedFile(url) ? '附件' : fileName(url))
  link.addEventListener('dblclick', (e) => e.stopPropagation())
  if (isUploadedFile(url))
    void uploadedFileInfo(url)
      .then((info) => update(info.filename || '附件'))
      .catch(() => {})
  return link
}
