import { Modal } from '@arco-design/web-vue'
import { h } from 'vue'
import { safeImageURL } from './imageURL'

/** The full image in a centered dialog (never a side drawer). */
export function previewImage(src: string, title = '查看图片') {
  const url = safeImageURL(src)
  if (!url) return
  Modal.open({
    title,
    footer: false,
    width: 'auto',
    alignCenter: true,
    modalClass: 'image-preview-modal',
    content: () => h('img', { class: 'image-preview-full', src: url, alt: title }),
  })
}
