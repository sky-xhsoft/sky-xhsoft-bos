import { Modal } from '@arco-design/web-vue'
export function confirmDiscard(dirty: boolean, discard: () => void) {
  if (!dirty) {
    discard()
    return
  }
  Modal.confirm({
    title: '放弃未保存的修改？',
    content: '离开后，当前修改不会保存。',
    okText: '放弃修改',
    cancelText: '继续编辑',
    okButtonProps: { status: 'danger' },
    onOk: discard,
  })
}
