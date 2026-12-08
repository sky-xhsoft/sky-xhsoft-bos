import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import type { IEditorConfig, IToolbarConfig } from '@wangeditor/editor'
import type { Field } from '../../api'
import RichtextEditor from './RichtextEditor.vue'
import { uploadImage } from './imageUpload'

const adapter = vi.hoisted(() => ({
  normalize: vi.fn(),
  config: {} as Partial<IEditorConfig>,
  toolbar: {} as Partial<IToolbarConfig>,
  emit: undefined as ((event: string, ...args: unknown[]) => void) | undefined,
  instance: {
    getHtml: vi.fn(() => '<p>正文</p>'),
    setHtml: vi.fn(),
    updateView: vi.fn(),
    disable: vi.fn(),
    enable: vi.fn(),
    destroy: vi.fn(),
    dangerouslyInsertHtml: vi.fn(),
    getEditableContainer: () => document.createElement('div'),
  },
}))
vi.mock('@wangeditor/editor', () => ({ DomEditor: { normalizeContent: adapter.normalize } }))
vi.mock('./imageUpload', () => ({ uploadImage: vi.fn() }))
vi.mock('@wangeditor/editor-for-vue', async () => {
  const { h, onMounted } = await import('vue')
  return {
    Editor: {
      props: ['defaultConfig', 'modelValue'],
      emits: ['onCreated', 'onChange', 'customPaste', 'customAlert'],
      setup(
        props: { defaultConfig: Partial<IEditorConfig> },
        ctx: { emit: (event: string, ...args: unknown[]) => void; attrs: Record<string, unknown> },
      ) {
        adapter.config = props.defaultConfig
        adapter.emit = ctx.emit
        onMounted(() => ctx.emit('onCreated', adapter.instance))
        return () =>
          h('div', {
            class: 'editor-adapter',
            onClick: () =>
              ctx.emit('customPaste', adapter.instance, new ClipboardEvent('paste'), () => {}),
          })
      },
    },
    Toolbar: {
      props: ['editor', 'defaultConfig'],
      setup(props: { defaultConfig: Partial<IToolbarConfig> }) {
        adapter.toolbar = props.defaultConfig
        return () => h('div')
      },
    },
  }
})
let app: App
let host: HTMLDivElement
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
})
it('uses adapter events, uploads with the shared API, keeps row height and disposes the editor', async () => {
  const state = reactive({ disabled: false, value: '<p>正文</p>' })
  const update = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(RichtextEditor, {
      field: { label: '内容', display_rows: 14 } as Field,
      modelValue: state.value,
      'onUpdate:modelValue': update,
      disabled: state.disabled,
    }),
  )
  app.mount(host)
  await nextTick()
  adapter.emit!('onChange', adapter.instance)
  expect(update).not.toHaveBeenCalled()
  adapter.instance.getHtml.mockReturnValue('<p>编辑</p>')
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenCalledWith('<p>编辑</p>')
  // The real adapter can fire onChange synchronously inside setHtml.
  adapter.instance.setHtml.mockImplementation(() => adapter.emit!('onChange', adapter.instance))
  state.value = '<p>服务器</p><img src="/api/files/' + 'a'.repeat(32) + '">'
  const normalized =
    '<p>服务器<img src="/api/files/' + 'a'.repeat(32) + '" style="width: 100%;"></p>'
  adapter.instance.getHtml.mockReturnValue(normalized)
  await nextTick()
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenCalledOnce()
  expect(adapter.instance.setHtml).toHaveBeenCalledWith(state.value)
  // Image/selection callbacks after normalization must not create a new draft.
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenCalledOnce()
  adapter.instance.getHtml.mockReturnValue(normalized + '<p>真实修改</p>')
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenLastCalledWith(normalized + '<p>真实修改</p>')
  expect(adapter.config.customPaste).toBeUndefined()
  expect(adapter.config.customAlert).toBeUndefined()
  expect(adapter.config.onCreated).toBeUndefined()
  expect(adapter.toolbar.toolbarKeys).toContain('uploadImage')
  expect(adapter.toolbar.toolbarKeys).not.toContain('insertVideo')
  expect(adapter.toolbar.toolbarKeys).not.toContain('uploadVideo')
  expect((host.querySelector('.editor-adapter') as HTMLElement).style.height).toBe('336px')
  const preventDefault = vi.fn()
  const allow = vi.fn()
  adapter.emit!(
    'customPaste',
    adapter.instance,
    {
      clipboardData: {
        getData: () =>
          '<p>粘贴<strong>格式</strong></p><img src=x onerror=alert(1)><iframe>bad</iframe>',
      },
      preventDefault,
    },
    allow,
  )
  expect(allow).toHaveBeenCalledWith(false)
  expect(preventDefault).toHaveBeenCalledOnce()
  expect(adapter.instance.dangerouslyInsertHtml).toHaveBeenCalledWith(
    '<p>粘贴<strong>格式</strong></p><img>',
  )
  const picker = host.querySelector<HTMLInputElement>('input[type="file"]')!
  const nativeClick = vi.spyOn(picker, 'click').mockImplementation(() => {})
  adapter.config.MENU_CONF!.uploadImage.customBrowseAndUpload(vi.fn())
  expect(nativeClick).toHaveBeenCalledOnce()
  const upload = adapter.config.MENU_CONF!.uploadImage.customUpload
  const insert = vi.fn()
  vi.mocked(uploadImage).mockResolvedValue('/api/files/' + 'a'.repeat(32))
  const file = new File(['image'], 'test.png', { type: 'image/png' })
  await upload(file, insert)
  expect(uploadImage).toHaveBeenCalledWith(file)
  expect(insert).toHaveBeenCalledWith('/api/files/' + 'a'.repeat(32), 'test.png', '')
  state.disabled = true
  await nextTick()
  expect(adapter.instance.disable).toHaveBeenCalledOnce()
  const updatesBeforeDisabled = update.mock.calls.length
  adapter.instance.getHtml.mockReturnValue('<p>禁用期间的延迟回调</p>')
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenCalledTimes(updatesBeforeDisabled)
  await upload(file, insert)
  expect(insert).toHaveBeenCalledOnce()
  vi.mocked(uploadImage).mockRejectedValue(new Error('上传失败'))
  await upload(file, insert)
  await nextTick()
  expect(host.querySelector('[role="alert"]')?.textContent).toBe('上传失败')
  state.disabled = false
  await nextTick()
  expect(adapter.instance.enable).toHaveBeenCalledOnce()
  adapter.instance.destroy.mockImplementation(() => adapter.emit!('onChange', adapter.instance))
  const updatesBeforeDestroy = update.mock.calls.length
  app.unmount()
  expect(update).toHaveBeenCalledTimes(updatesBeforeDestroy)
  expect(adapter.instance.destroy).toHaveBeenCalledOnce()
})

it('finishes table normalization and list rendering before the baseline and still emits user paragraphs', async () => {
  const raw = '<ul><li>档案</li></ul><table><tbody><tr><td>说明</td></tr></tbody></table>'
  const normalized = raw + '<p><br></p>'
  adapter.instance.getHtml.mockReturnValue(raw)
  adapter.normalize.mockImplementation(() => {
    adapter.instance.getHtml.mockReturnValue(normalized.replace('<ul>', '').replace('</ul>', ''))
    adapter.emit!('onChange', adapter.instance)
  })
  adapter.instance.updateView.mockImplementation(() => {
    adapter.instance.getHtml.mockReturnValue(normalized)
    adapter.emit!('onChange', adapter.instance)
  })
  const update = vi.fn()
  host = document.createElement('div')
  document.body.append(host)
  app = createApp(() =>
    h(RichtextEditor, {
      field: { label: '内容' } as Field,
      modelValue: raw,
      'onUpdate:modelValue': update,
    }),
  )
  app.mount(host)
  await nextTick()
  adapter.instance.getHtml.mockReturnValue(normalized)
  adapter.emit!('onChange', adapter.instance)
  expect(update).not.toHaveBeenCalled()
  expect(adapter.normalize).toHaveBeenCalledWith(adapter.instance)
  adapter.instance.getHtml.mockReturnValue(normalized + '<p>用户新增</p>')
  adapter.emit!('onChange', adapter.instance)
  expect(update).toHaveBeenCalledWith(normalized + '<p>用户新增</p>')
})
