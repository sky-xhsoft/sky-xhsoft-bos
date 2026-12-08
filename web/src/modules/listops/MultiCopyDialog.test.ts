/* eslint vue/one-component-per-file: "off" -- The modal stub keeps its slots in the test host. */
import { createApp, defineComponent, h, nextTick } from 'vue'
import ArcoVue, { Modal } from '@arco-design/web-vue'
import { expect, it, vi } from 'vitest'
import { api, type Field, type Model } from '../../api'
import MoreActions from './MoreActions.vue'
import { canCopyDetails, useMultiCopy } from './useMultiCopy'
import type { Plan } from './types'

vi.mock('../../api', async (actual) => ({ ...(await actual<object>()), api: vi.fn() }))

function field(key: string, label: string, type: Field['type'] = 'text'): Field {
  return {
    id: 1,
    key,
    label,
    original: key.toUpperCase(),
    type,
    mask: '1111111111',
    required: key === 'name',
    modifiable: true,
    obtain: 'input',
    default: null,
    physical: true,
  }
}
const fields = [
  field('description', '显示名称'),
  field('orderno', '序号', 'number'),
  field('name', '名称'),
  field('memo', '备注'),
]
const model: Model = {
  id: 3,
  name: 'sample',
  label: '示例',
  mask: 'QA',
  fields,
  ak: 'name',
  dk: 'description',
  layouts: [],
  tabs: [],
  default_layout: 0,
}
function plan(): Plan {
  return {
    id: 'multi',
    kind: 'copy',
    table: 'sample',
    strategy: 'per-row',
    state: 'prepared',
    copy_unique: ['name'],
    fields: fields.map((f) => ({ ...f, create: true, read: true, modify: true, export: true })),
    rows: ['Alpha', 'Beta'].map((name, i) => ({
      index: i + 1,
      action: 'create',
      record: { id: String(i + 8), version: '1', values: { name, description: '来源' + name } },
      draft: { name: null, description: '来源' + name, orderno: 41 + i * 10, memo: '备注' + i },
      details: [{ table: 'line', label: '明细', count: i + 1, readable: true, creatable: true }],
    })),
  }
}

it.each(['retry', 'discard'])(
  'keeps both views in sync and locates saved rows after %s',
  async (finish) => {
    const prepared = plan()
    const results = [
      {
        rows: [
          { index: 1, success: false, error: '名称已存在' },
          { index: 2, success: true, id: '102' },
        ],
      },
      {
        rows: [
          { index: 2, success: true, id: '102' },
          { index: 1, success: true, id: '101' },
        ],
      },
    ]
    const writes: { rows: Record<string, unknown>[]; detail_rows: number[] }[] = []
    vi.mocked(api).mockImplementation(async (path, _method, body) => {
      if (path.endsWith('/capabilities'))
        return { create: true, schema: { fields: prepared.fields, unique_keys: [['name']] } }
      if (path.endsWith('/plans/copy')) {
        expect(body).toMatchObject({
          query: { scope: 'selected', ids: ['8', '9'] },
          strategy: 'per-row',
        })
        return prepared
      }
      if (path.endsWith('/execute')) {
        writes.push(body as (typeof writes)[number])
        return results.shift()
      }
      return {}
    })
    const host = document.createElement('div')
    document.body.append(host)
    const copied = vi.fn()
    const app = createApp(MoreActions, {
      model,
      total: 2,
      save: async () => true,
      discard: async () => {},
      context: {
        table: 'sample',
        appliedQuery: { filter: {}, sort: '', direction: '' },
        page: 1,
        pageSize: 10,
        rows: [{ id: '8' }, { id: '9' }],
        selectedIds: ['8', '9'],
        hasUnsavedChanges: false,
      },
      onCopied: copied,
    })
    app.use(ArcoVue)
    app.component(
      'AModal',
      defineComponent({
        props: { visible: Boolean },
        setup(props, { slots }) {
          return () =>
            props.visible
              ? h('section', [slots.title?.(), slots.default?.(), slots.footer?.()])
              : null
        },
      }),
    )
    const root = app.mount(host) as unknown as { copy: () => Promise<void> }
    const click = async (label: string) => {
      const el = [...host.querySelectorAll<HTMLElement>('button,a')].find(
        (el) => el.textContent?.trim() === label,
      )
      expect(el, label).toBeTruthy()
      el!.click()
      await nextTick()
    }
    const type = async (input: HTMLInputElement, value: string) => {
      input.value = value
      input.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
    }
    try {
      await root.copy()
      await nextTick()
      const headers = () =>
        [...host.querySelectorAll('.copy-grid th')].map((el) => el.textContent?.trim())
      expect(headers()).toEqual(['#', '来源记录', '显示名称', '名称 *（须唯一）', '序号', '结果'])
      expect(host.textContent).toContain('来源Alpha #8')
      expect(host.querySelectorAll('.copy-grid td.invalid')).toHaveLength(2)
      await click('显示全部字段（4）')
      expect(headers()).toContain('备注')
      await click('收起其余字段')
      await click('逐行编辑（完整表单）')
      expect(host.querySelector('.object-field.field-invalid[data-field-key="name"]')).toBeTruthy()
      expect(host.querySelector('[data-field-key="memo"]')).toBeTruthy()
      await type(host.querySelector('input[aria-label="名称"]')!, '手填')
      const panel = host.querySelector('.copy-body')!
      panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
      await nextTick()
      expect(host.querySelector('aside [aria-current=true]')?.textContent).toContain('Beta')
      const details = host.querySelector<HTMLInputElement>('.notice-details input')!
      expect(details.checked).toBe(false)
      details.click()
      await nextTick()
      await click('上一条')
      expect(host.querySelector<HTMLInputElement>('.notice-details input')!.checked).toBe(false)
      await click('返回表格视图')
      await click('应用到未填写的行')
      await click('保存并新增（2 条）')
      await vi.waitFor(() => expect(host.textContent).toContain('失败：名称已存在'))
      expect(writes[0]).toMatchObject({
        rows: [{ name: '手填' }, { name: 'Beta_copy' }],
        detail_rows: [2],
      })
      expect(host.querySelectorAll('.copy-grid tbody tr')).toHaveLength(1)
      expect(copied).not.toHaveBeenCalled()
      if (finish === 'discard') {
        const confirm = vi
          .spyOn(Modal, 'confirm')
          .mockImplementationOnce(() => ({ close: vi.fn(), update: vi.fn() }))
        try {
          await click('取消')
          expect(confirm).toHaveBeenCalledOnce()
          confirm.mock.calls[0]![0].onOk!()
          await vi.waitFor(() => expect(copied).toHaveBeenCalledWith([102]))
          expect(writes).toHaveLength(1)
          expect(host.querySelector('.copy-body')).toBeNull()
        } finally {
          confirm.mockRestore()
        }
        return
      }
      await type(host.querySelector('.copy-grid input[aria-label="名称"]')!, '更正')
      await click('保存并新增（1 条）')
      await vi.waitFor(() => expect(copied).toHaveBeenCalledWith([102, 101]))
      expect(writes[1]?.rows.map((r) => r.name)).toEqual(['更正', 'Beta_copy'])
      expect(host.querySelector('.copy-body')).toBeNull()
    } finally {
      app.unmount()
      host.remove()
    }
  },
)

it('replays an interrupted request with the same key and retries a confirmed failure with a new key', async () => {
  const copy = useMultiCopy(plan(), model)
  copy.fillNames()
  const failed = {
    rows: [
      { index: 1, error: '占用' },
      { index: 2, success: true, id: '102' },
    ],
  }
  vi.mocked(api)
    .mockReset()
    .mockRejectedValueOnce(new Error('连接中断'))
    .mockResolvedValueOnce(failed)
    .mockResolvedValueOnce({
      rows: [
        { index: 1, success: true, id: '101' },
        { index: 2, success: true, id: '102' },
      ],
    })
  await expect(copy.execute()).rejects.toThrow('连接中断')
  expect(copy.remaining.value).toHaveLength(2)
  expect(await copy.execute()).toEqual([102])
  expect(await copy.execute()).toEqual([101])
  const bodies = vi.mocked(api).mock.calls.map((args) => args[2] as { key: string })
  expect(bodies[0]).toEqual(bodies[1])
  expect(bodies[1]!.key).not.toBe(bodies[2]!.key)
})

it('does not apply a suffix without a readable source name or allow blocked details', () => {
  const prepared = plan()
  delete prepared.rows[0]!.record.values.name
  prepared.rows[0]!.details![0]!.copy_blocked = '明细不可复制'
  const copy = useMultiCopy(prepared, model)
  copy.fillNames()
  expect(canCopyDetails(prepared.rows[0]!)).toBe(false)
  expect(copy.remaining.value[0]!.values.name).toBeNull()
  expect(copy.status(copy.remaining.value[0]!)).toBe('待填写：名称')
  expect(copy.status(copy.remaining.value[1]!)).toBe('就绪')
})

it('keeps a generated display key out of the new record form', () => {
  const prepared = plan()
  const numberField = { ...field('document_no', '单据编号'), obtain: 'sheetNo' }
  prepared.rows[0]!.record.values.document_no = 'OLD-123'
  const copy = useMultiCopy(prepared, {
    ...model,
    dk: 'document_no',
    fields: [...fields, numberField],
  })
  expect(copy.sourceLabel(copy.remaining.value[0]!)).toBe('OLD-123 #8')
  expect(copy.remaining.value[0]!.values.document_no).toBeNull()
})
