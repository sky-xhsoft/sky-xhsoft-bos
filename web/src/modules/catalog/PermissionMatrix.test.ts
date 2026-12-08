import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import Arco from '@arco-design/web-vue'
import PermissionMatrix from './PermissionMatrix.vue'
import { api } from '../../api'
import { Message } from '../../components/common/messages'

vi.mock('../../api', () => ({ api: vi.fn() }))
vi.mock('../../components/common/messages', () => ({ Message: { success: vi.fn() } }))
let app: App
afterEach(() => {
  app?.unmount()
  document.body.innerHTML = ''
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})
async function settle() {
  for (let i = 0; i < 10; i++) await nextTick()
}
function row(id: number, label: string) {
  return {
    directory_id: id,
    permission: 0,
    scope: { kind: 'true' },
    filterdesc: '',
    table: 't_' + id,
    label,
    subsystem_id: 1,
    subsystem: '教学',
    category_id: 2,
    category: '档案',
  }
}
function stubs() {
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({ matches: false, addListener: vi.fn(), removeListener: vi.fn() })),
  )
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
}
async function mount(matrix: unknown) {
  stubs()
  vi.mocked(api).mockImplementation(async (path: string) =>
    path.startsWith('/data/sys_groups')
      ? { rows: [{ id: 8, name: '测试组', sys_client_id: 1 }] }
      : matrix,
  )
  const root = document.createElement('div')
  document.body.append(root)
  app = createApp(PermissionMatrix, { groupId: 8, memberCount: 2 }).use(Arco)
  app.mount(root)
  await settle()
  return root
}
const button = (root: HTMLElement, text: RegExp) =>
  [...root.querySelectorAll('button')].find((b) => text.test(b.textContent?.trim() ?? ''))!

it('submits live grants with their policy version and reports immediate effect', async () => {
  const root = await mount({
    group_id: 8,
    name: '测试组',
    description: '说明',
    version: 10,
    last_modified: { at: '2026-11-20T02:32:00Z', actor: '管理员' },
    rows: [row(7, '联系人'), row(8, '产品')],
  })
  expect(root.textContent).toContain('成员 2 人')
  expect(root.textContent).toContain('上次修改')
  expect(root.textContent).toContain('提交后立即生效，并记入审计日志')
  root.querySelector<HTMLInputElement>('input[aria-label="联系人 读"]')!.click()
  await settle()
  expect(root.textContent).toContain('已修改 1 张表')
  button(root, /^提交（1）$/).click()
  await settle()
  expect(api).toHaveBeenCalledWith('/b/groups/8/permissions', 'PUT', {
    version: 10,
    changes: [
      {
        directory_id: 7,
        permission: 1,
        scope: { kind: 'true' },
        fkfilters: undefined,
        filterdesc: '',
      },
    ],
  })
  expect(Message.success).toHaveBeenCalledWith('保存成功，已生效')
  expect(vi.mocked(api).mock.calls.some(([path]) => path.includes('RELOAD_SCHEMA'))).toBe(false)
})

it('applies the header checkbox to filtered rows only and undoes all changes', async () => {
  const root = await mount({
    group_id: 8,
    name: '测试组',
    description: '',
    version: 1,
    rows: [row(7, '联系人'), row(8, '产品')],
  })
  const search = root.querySelector<HTMLInputElement>('input[aria-label="搜索表或目录"]')!
  search.value = '联系人'
  search.dispatchEvent(new Event('input'))
  await settle()
  root.querySelector<HTMLInputElement>('input[aria-label="全部 读"]')!.click()
  await settle()
  expect(root.textContent).toContain('已修改 1 张表：联系人')
  button(root, /撤销全部修改/).click()
  await settle()
  expect(root.textContent).toContain('没有未提交的修改')
})

it('saves the organization subtree selected in the range panel', async () => {
  const root = await mount({
    group_id: 8,
    version: 10,
    rows: [{ ...row(7, '联系人'), permission: 1 }],
  })
  vi.mocked(api).mockResolvedValueOnce({
    fields: [
      { key: 'sys_org_id', label: '所属组织', type: 'number', physical: true },
      { key: 'name', label: '名称', type: 'text', physical: true },
    ],
  })
  button(root, /^设置$/).click()
  await settle()
  async function select(label: string, value: string) {
    const control = root.querySelector<HTMLSelectElement>(`select[aria-label="${label}"]`)!
    control.value = value
    control.dispatchEvent(new Event('change'))
    await settle()
  }
  await select('条件组合', 'predicate')
  await select('取值来源', 'orgAndDescendants')
  expect(root.querySelector('[aria-label="生效条件"]')?.textContent).toContain(
    '所属组织 包含在 当前组织及下级',
  )
  await select('范围字段', 'name')
  expect(root.querySelector('option[value="orgAndDescendants"]')).toBeNull()
  expect(root.querySelector<HTMLSelectElement>('select[aria-label="取值来源"]')?.value).toBe('')
  expect(root.querySelector<HTMLSelectElement>('select[aria-label="比较方式"]')?.value).toBe('eq')
  expect(root.querySelector('input[aria-label="条件值"]')).not.toBeNull()
  expect(root.querySelector('[aria-label="生效条件"]')?.textContent).not.toContain('当前组织及下级')
  await select('范围字段', 'sys_org_id')
  // I5: the value input keeps its name and takes the field's type (number → spinbutton).
  expect(root.querySelector<HTMLInputElement>('input[aria-label="条件值"]')!.type).toBe('number')
  await select('取值来源', 'orgAndDescendants')
  await select('比较方式', 'notIn')
  button(root, /^确定$/).click()
  await settle()
  button(root, /^提交（1）$/).click()
  await settle()
  expect(api).toHaveBeenCalledWith(
    '/b/groups/8/permissions',
    'PUT',
    expect.objectContaining({
      changes: [
        expect.objectContaining({
          scope: {
            kind: 'predicate',
            field: 'sys_org_id',
            op: 'notIn',
            context: 'orgAndDescendants',
          },
        }),
      ],
    }),
  )
})

it('submits a query and claim relation through the range panel', async () => {
  const root = await mount({
    group_id: 8,
    version: 10,
    rows: [{ ...row(7, '对象'), permission: 3 }],
  })
  vi.mocked(api).mockResolvedValueOnce({
    fields: [
      { key: 'team_id', label: '所属团队', type: 'number', physical: true, reference_name: 'team' },
    ],
  })
  button(root, /^设置$/).click()
  await settle()
  const editor = root.querySelector<HTMLElement>('[aria-label="按操作关系范围"]')!
  editor.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click()
  await settle()
  button(editor, /^添加授权规则$/).click()
  await settle()
  editor.querySelector<HTMLInputElement>('input[value="query"]')!.click()
  editor.querySelector<HTMLInputElement>('input[value="claim"]')!.click()
  const select = async (control: HTMLSelectElement, value: string) => {
    control.value = value
    control.dispatchEvent(new Event('change'))
    await settle()
  }
  await select(editor.querySelector<HTMLSelectElement>('[aria-label="条件组合"]')!, 'true')
  button(editor, /^添加关系$/).click()
  await settle()
  vi.mocked(api).mockResolvedValueOnce({
    fields: [
      {
        key: 'manager_id',
        label: '主管',
        type: 'number',
        physical: true,
        reference_name: 'sys_users',
      },
    ],
  })
  await select(editor.querySelector<HTMLSelectElement>('[aria-label="当前表外键"]')!, 'team_id')
  await select(
    editor.querySelectorAll<HTMLSelectElement>('[aria-label="条件组合"]')[1]!,
    'predicate',
  )
  await select(editor.querySelector<HTMLSelectElement>('[aria-label="取值来源"]')!, 'userId')
  button(root, /^确定$/).click()
  await settle()
  expect(root.textContent).toContain('按操作关系范围（1 条规则）')
  button(root, /^提交（1）$/).click()
  await settle()
  expect(api).toHaveBeenCalledWith(
    '/b/groups/8/permissions',
    'PUT',
    expect.objectContaining({
      changes: [
        expect.objectContaining({
          relation_policy: {
            enabled: true,
            rules: [
              {
                operations: ['query', 'claim'],
                condition: { kind: 'true' },
                path: [
                  {
                    direction: 'forward',
                    table: 'team',
                    field: 'team_id',
                    condition: {
                      kind: 'predicate',
                      field: 'manager_id',
                      op: 'eq',
                      context: 'userId',
                    },
                  },
                ],
              },
            ],
          },
        }),
      ],
    }),
  )
})
