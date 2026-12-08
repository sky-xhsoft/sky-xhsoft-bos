/* eslint-disable vue/one-component-per-file -- Lightweight hosts around the real DataTable toolbar. */
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import type { RelatedTarget } from '../../modules/catalog/relatedTarget'
import DataTable from './DataTable.vue'
const state = vi.hoisted(() => ({
  emit: undefined as ((target: RelatedTarget) => void) | undefined,
  placements: [] as unknown[],
}))
// The list state is not under test: every ref starts empty, every action is a no-op.
vi.mock('../../composables/useListTable', async () => {
  const { ref } = await import('vue')
  const lists = new Set([
    'rows',
    'selected',
    'columns',
    'conditions',
    'legends',
    'quickFields',
    'filters',
  ])
  const functions = new Set(
    'showCopy showCopies highlightedIds firstIds adjacent timeoutRefresh timeoutWait quickSearch refresh saveChanges stageNewRow stageExistingRow toggleEditing cancelChanges favorite refreshModel applyView changeLayout turnPage pageSize remove search reset clearFilters load sortChanged sortColumn sortPriority resized remembered reloadRows changed'.split(
      ' ',
    ),
  )
  const model = { name: 't', label: 'T', mask: 'AMDQ', fields: [], tabs: [], layouts: [] }
  return {
    useListTable: () => {
      const cache = new Map<string, unknown>()
      return new Proxy(
        {},
        {
          get(_, key: string) {
            if (!cache.has(key))
              cache.set(
                key,
                lists.has(key)
                  ? ref([])
                  : functions.has(key)
                    ? vi.fn()
                    : ref(
                        key === 'model'
                          ? model
                          : key === 'dirtyCount' || key === 'total'
                            ? 0
                            : undefined,
                      ),
              )
            return cache.get(key)
          },
        },
      )
    },
  }
})
vi.mock('../../modules/catalog/ActionBar.vue', async () => {
  const { defineComponent } = await import('vue')
  return {
    default: defineComponent({
      props: { placements: { type: Array, default: () => [] } },
      emits: ['related'],
      setup(props, { emit }) {
        state.placements = props.placements
        state.emit = (target: RelatedTarget) => emit('related', target)
        return () => null
      },
    }),
  }
})
vi.mock('./ListToolbar.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      setup(_, { slots }) {
        return () => h('div', [slots.actions?.()])
      },
    }),
  }
})
let app: App, host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  state.emit = undefined
})
it('forwards effect 11 from the list toolbar actions to the host page', async () => {
  const related = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() => h(DataTable, { table: 't', onRelated: related }))
  const passthrough = defineComponent({
    setup(_, { slots }) {
      return () => h('div', [slots.default?.()])
    },
  })
  for (const name of ['a-modal', 'a-alert', 'a-button', 'a-spin', 'a-tag'])
    app.component(name, passthrough)
  app.mount(host)
  for (let i = 0; i < 10; i++) await nextTick()
  expect(state.placements).toEqual(['listbutton', 'listmenuitem'])
  const target = { table: 'child', filter: { master_id: '1' } }
  state.emit!(target)
  expect(related).toHaveBeenCalledWith(target)
})
