import { inject, type InjectionKey, type Ref } from 'vue'
import type { Model, Row } from '../api'
import type { useObjectEditor } from '../composables/useObjectEditor'
export interface ExtensionContext {
  editor: ReturnType<typeof useObjectEditor>
  selected: Ref<Row[]>
  listModel: Ref<Model | undefined>
  locked: Ref<boolean>
  openObject?: (table: string, id: number, section: string) => Promise<boolean>
  requestedObjectSection?: Ref<{ table: string; id: number; section: string } | undefined>
}
export const extensionContext: InjectionKey<ExtensionContext> = Symbol('table-extensions')
export function useExtensionContext() {
  const context = inject(extensionContext)
  if (!context) throw new Error('Table extension requires DataPage')
  return context
}
