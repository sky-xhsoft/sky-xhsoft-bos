import { afterEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import type { Model } from '../api'
import { dataApi } from '../views/dataSources'
import { prepareRichtextValidation } from '../components/common/richtextDisplay'
import { useObjectEditor } from './useObjectEditor'

vi.mock('../views/dataSources', () => ({ dataApi: vi.fn() }))
vi.mock('../components/common/richtextDisplay', () => ({ prepareRichtextValidation: vi.fn() }))
vi.mock('../components/common/messages', () => ({ Message: { success: vi.fn() } }))

const model: Model = {
  id: 1,
  name: 'example',
  label: '对象',
  mask: 'AMQ',
  default_layout: 1,
  layouts: [],
  tabs: [],
  fields: [
    {
      id: 11,
      key: 'name',
      original: 'NAME',
      label: '名称',
      type: 'text',
      required: true,
      default: null,
      physical: true,
      modifiable: true,
      mask: '1111111111',
      obtain: 'byPage',
    },
  ],
}
let app: App, host: HTMLElement
let editor: ReturnType<typeof useObjectEditor>
async function setup() {
  vi.mocked(prepareRichtextValidation).mockReturnValue(undefined)
  vi.mocked(dataApi).mockImplementation(async (path) =>
    structuredClone(
      path.includes('screen=1')
        ? { model, record: { id: 1, name: '原名称' } }
        : path.startsWith('/meta/')
          ? model
          : { id: 1, name: '原名称' },
    ),
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(
    defineComponent({
      setup() {
        editor = useObjectEditor()
        return () =>
          h('div', { class: 'arco-modal record-content' }, [
            h(
              'fieldset',
              { disabled: editor.saving.value, inert: editor.saving.value || undefined },
              [h('label', { 'data-field-key': 'name' }, [h('input', { 'aria-label': '名称' })])],
            ),
          ])
      },
    }),
  )
  app.mount(host)
  // jsdom has no layout; the modal is mounted and visible in this rendering host.
  vi.spyOn(host.querySelector<HTMLElement>('.arco-modal')!, 'getClientRects').mockReturnValue([
    new DOMRect(0, 0, 400, 300),
  ] as unknown as DOMRectList)
  await editor.open('example', 1)
  await nextTick()
  return {
    input: host.querySelector('input')!,
    fieldset: host.querySelector('fieldset')!,
  }
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.restoreAllMocks()
  vi.clearAllMocks()
})

it.each(['client', 'server'] as const)(
  'focuses %s field errors only after controls are enabled',
  async (kind) => {
    const { input, fieldset } = await setup()
    const blockedAtFocus: boolean[] = []
    const focus = input.focus.bind(input)
    vi.spyOn(input, 'focus').mockImplementation((options) => {
      blockedAtFocus.push(fieldset.disabled || fieldset.hasAttribute('inert'))
      focus(options)
    })
    editor.form.value.name = kind === 'client' ? '' : '重复名称'
    editor.dirty.value = true
    if (kind === 'server') vi.mocked(dataApi).mockRejectedValueOnce(new Error('名称重复'))
    expect(await editor.save()).toBe(false)
    expect(editor.error.value).toContain('1 个字段需要修改')
    expect(blockedAtFocus).toEqual([false])
    expect(document.activeElement).toBe(input)
    expect(editor.saving.value).toBe(false)
    if (kind === 'client')
      expect(vi.mocked(dataApi).mock.calls.some(([, method]) => method === 'PATCH')).toBe(false)
  },
)

it('keeps asynchronous validation busy and rejects a second save', async () => {
  const { fieldset } = await setup()
  let finish!: () => void
  const preparing = new Promise<(value: unknown) => string>((resolve) => {
    finish = () => resolve(String)
  })
  vi.mocked(prepareRichtextValidation).mockReturnValue(preparing)
  editor.form.value.name = ''
  const saving = editor.save()
  await nextTick()
  expect(editor.saving.value).toBe(true)
  expect(fieldset.disabled).toBe(true)
  expect(await editor.save()).toBe(false)
  finish()
  expect(await saving).toBe(false)
  expect(vi.mocked(prepareRichtextValidation)).toHaveBeenCalledTimes(1)
  expect(vi.mocked(dataApi).mock.calls.some(([, method]) => method === 'PATCH')).toBe(false)
})
