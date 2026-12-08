import { defineComponent, h, type Component } from 'vue'
import type { Model } from '../api'
type ExtensionModule = { tableExtensions: Record<string, Component> }
export function createExtensionRegistry(modules: Record<string, ExtensionModule>) {
  const registry = new Map<string, Component>()
  for (const [path, module] of Object.entries(modules)) {
    for (const [key, component] of Object.entries(module.tableExtensions)) {
      if (registry.has(key)) throw new Error(`重复模板扩展：${key} (${path})`)
      registry.set(key, component)
    }
  }
  const groups = new Map<string, Component>()
  return (model: Model | undefined, placement: string) => {
    const keys = model?.extensions?.[placement]
    if (keys && keys.length > 1) {
      const signature = JSON.stringify(keys)
      if (!groups.has(signature)) {
        const parts = keys.map((key) => registry.get(key))
        if (parts.some((part) => !part)) return undefined
        groups.set(
          signature,
          defineComponent({
            inheritAttrs: false,
            setup:
              (_, { attrs, slots }) =>
              () =>
                parts.map((part, i) => h(part!, { ...attrs, key: keys[i] }, slots)),
          }),
        )
      }
      return groups.get(signature)
    }
    const key = keys ? keys[0] : model?.ui?.[placement]
    return typeof key === 'string' ? registry.get(key) : undefined
  }
}
const modules = import.meta.glob<ExtensionModule>('../modules/*/extensions.ts', { eager: true })
export const resolveExtension = createExtensionRegistry(modules)
