import { Modal } from '@arco-design/web-vue'
import { api } from '../../api'

export async function checkDuplicates(
  table: string,
  id: number | null,
  values: Record<string, unknown>,
  review = false,
) {
  const result = await api<{ ids: number[]; block: boolean }>(
    `/duplicates/${table}/match`,
    'POST',
    { id: id ?? 0, values },
  )
  if (!result.ids.length) {
    if (review) Modal.info({ title: '查重', content: '没有匹配的可见记录' })
    return true
  }
  const content = '匹配记录 ID：' + result.ids.join('、')
  if (review || result.block) {
    Modal.info({ title: result.block ? '查重规则阻止保存' : '查重结果', content })
    return !result.block
  }
  return new Promise<boolean>((resolve) =>
    Modal.confirm({
      title: '发现相似记录，继续保存？',
      content,
      onOk: () => resolve(true),
      onCancel: () => resolve(false),
    }),
  )
}
