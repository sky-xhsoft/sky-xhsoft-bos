import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ViewColumnList from './ViewColumnList.vue'
let app: App
let host: HTMLElement
afterEach(() => {
  app?.unmount()
  host?.remove()
})
it('keeps two grid cells, reflects selection/direction, and emits all editing intents', async () => {
  const state = reactive({
    kind: 'o' as const,
    entries: [
      { c: 'T.A', d: '<年龄>', t: false },
      { c: 'T.B', d: '姓名', t: true },
    ],
    selected: [1],
    active: true,
  })
  const activate = vi.fn(),
    select = vi.fn(),
    add = vi.fn(),
    remove = vi.fn(),
    move = vi.fn(),
    edit = vi.fn(),
    reverse = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(ViewColumnList, {
      ...state,
      onActivate: activate,
      onSelect: select,
      onAdd: add,
      onRemove: remove,
      onMove: move,
      onEdit: edit,
      onReverse: reverse,
    }),
  )
  app.mount(host)
  expect(host.children).toHaveLength(2)
  expect(host.querySelector('年龄')).toBeNull()
  const list = host.querySelector('select')!
  expect([...list.options].map((o) => [o.text, o.selected])).toEqual([
    ['<年龄>(降序)', false],
    ['姓名(升序)', true],
  ])
  list.dispatchEvent(new Event('focus'))
  list.options[0]!.selected = true
  list.dispatchEvent(new Event('change'))
  list.dispatchEvent(new Event('dblclick'))
  for (const b of host.querySelectorAll<HTMLButtonElement>('button')) b.click()
  expect(activate).toHaveBeenCalledOnce()
  expect(select).toHaveBeenCalledWith([0, 1])
  expect(edit).toHaveBeenCalledOnce()
  expect(add).toHaveBeenCalledOnce()
  expect(remove).toHaveBeenCalledOnce()
  expect(move.mock.calls).toEqual([[-1], [1]])
  expect(reverse).toHaveBeenCalledOnce()
  state.selected = [0]
  await nextTick()
  expect(list.selectedOptions[0]?.value).toBe('0')
})
