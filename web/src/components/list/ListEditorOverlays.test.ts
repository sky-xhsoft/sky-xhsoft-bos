import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ListEditorOverlays from './ListEditorOverlays.vue'
import type { ListFieldEditing } from '../../composables/listTypes'
import type { Field } from '../../api'
vi.mock('../common/ReferencePicker.vue', () => ({
  default: {
    props: {
      field: Object,
      modelValue: null,
      referenceRecord: Object,
      multiple: Boolean,
      visible: Boolean,
    },
    emits: ['confirm', 'update:visible'],
    setup(
      props: { multiple: boolean; modelValue: unknown; referenceRecord: { id: number } },
      { emit }: { emit: (event: string, value: unknown) => void },
    ) {
      return () =>
        h(
          'div',
          {
            class: 'picker',
            'data-multiple': String(props.multiple),
            'data-value': JSON.stringify(props.modelValue),
            'data-id': props.referenceRecord.id,
          },
          [
            h('button', { onClick: () => emit('confirm', { ids: [8], _revision: 'r1' }) }, '选择'),
            h('button', { onClick: () => emit('update:visible', false) }, '关闭引用'),
          ],
        )
    },
  },
}))
vi.mock('./InlineFieldDialog.vue', () => ({
  default: {
    props: { field: Object, record: Object },
    emits: ['confirm', 'cancel'],
    setup(
      props: { record: { id: number } },
      { emit }: { emit: (event: string, value?: unknown) => void },
    ) {
      return () =>
        h('div', { class: 'field-dialog', 'data-id': props.record.id }, [
          h('button', { onClick: () => emit('confirm', '附件') }, '保存'),
          h('button', { onClick: () => emit('cancel') }, '取消'),
        ])
    },
  },
}))
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('passes the original row/value and emits typed intents while transactions stay in the caller', async () => {
  const callback = vi.fn(),
    row = { id: 4, refs: { ids: [3], _revision: 'r1' } }
  const state = reactive<{ picking?: ListFieldEditing; fieldEditing?: ListFieldEditing }>({
    picking: { field: { key: 'refs', multiple: true } as Field, record: row, confirm: callback },
    fieldEditing: { field: { key: 'file' } as Field, record: row, confirm: callback },
  })
  const reference = vi.fn(),
    field = vi.fn(),
    close = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ListEditorOverlays, {
      ...state,
      onReferenceConfirmed: reference,
      onFieldSaved: field,
      onClose: close,
    }),
  )
  app.mount(host)
  expect(host.children).toHaveLength(2)
  expect(host.querySelector('.picker')?.getAttribute('data-value')).toBe(JSON.stringify(row.refs))
  expect(host.querySelector('.picker')?.getAttribute('data-multiple')).toBe('true')
  host.querySelectorAll<HTMLButtonElement>('button').forEach((b) => b.click())
  expect(reference).toHaveBeenCalledWith({ ids: [8], _revision: 'r1' })
  expect(field).toHaveBeenCalledWith('附件')
  expect(close.mock.calls).toEqual([['reference'], ['field']])
  expect(callback).not.toHaveBeenCalled()
  state.picking = undefined
  state.fieldEditing = undefined
  await nextTick()
  expect(host.children).toHaveLength(0)
})
