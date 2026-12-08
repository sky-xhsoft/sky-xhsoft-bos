import { csrfToken } from '../../api'

// Image upload for fields whose display control is image (POST /api/files). The server sniffs
// the file header; the checks here only give an early, clear message.
export const maxImageBytes = 5 << 20
const imageTypes = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']

/** A Chinese message when the file cannot be uploaded, '' when it may be. */
export function imageFileError(file: Pick<File, 'type' | 'size'>): string {
  // Browsers may leave the type empty for some files; the server decides then.
  if (file.type && !imageTypes.includes(file.type))
    return '格式不支持：只能上传 PNG、JPEG、GIF、WebP 图片'
  if (file.size > maxImageBytes) return '图片超过 5MB，请压缩后再上传'
  if (file.size === 0) return '图片文件为空'
  return ''
}

/** Uploads one image and resolves with its site address (/api/files/<id>). */
export function uploadImage(file: File, onProgress?: (percent: number) => void): Promise<string> {
  const error = imageFileError(file)
  if (error) return Promise.reject(new Error(error))
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/files')
    xhr.withCredentials = true
    xhr.setRequestHeader('X-XHSKY-CSRF', csrfToken())
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onerror = () => reject(new Error('上传失败：网络错误'))
    xhr.onload = () => {
      let data: { url?: string; error?: string } = {}
      try {
        data = JSON.parse(xhr.responseText)
      } catch {
        // A proxy page (e.g. 413 from nginx) is not JSON.
      }
      if (xhr.status >= 200 && xhr.status < 300 && data.url) return resolve(data.url)
      if (xhr.status === 401) window.dispatchEvent(new Event('xhsky-session-expired'))
      if (xhr.status === 413) return reject(new Error('图片超过 5MB，请压缩后再上传'))
      reject(new Error(data.error || `上传失败（${xhr.status}）`))
    }
    const form = new FormData()
    form.append('file', file)
    xhr.send(form)
  })
}

/** The first image among pasted or dropped items. */
export function firstImageFile(list?: DataTransfer | null): File | undefined {
  const files = Array.from(list?.files ?? [])
  return files.find((f) => f.type.startsWith('image/')) ?? files[0]
}
