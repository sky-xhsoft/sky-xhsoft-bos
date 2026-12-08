import type { Model } from './types'
export const metadataDraftMessage = '已保存为草稿，需在‘重新装载系统结构’后生效'
export function savedMessage(model: Model | undefined, fallback = '保存成功') {
  return model?.configuration ? metadataDraftMessage : fallback
}
