import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import type { MenuItem } from '../../api'
import CommandPalette, {
  type CommandPaletteModule,
  type CommandPaletteTarget,
} from './CommandPalette.vue'

let app: App | undefined
let host: HTMLDivElement | undefined

const sampleModules: CommandPaletteModule[] = [
  { id: 1, name: '客户关系', app_key: 'crm' },
  { id: 2, name: '系统管理', app_key: 'system' },
]

const sampleMenuItems: MenuItem[] = [
  {
    subsystem_id: 1,
    subsystem: 'CRM',
    module: 1,
    category_id: 10,
    category: '客户管理',
    table: 'c_customer',
    label: '客户档案',
    aliasname: 'khda',
  },
  {
    subsystem_id: 1,
    subsystem: 'CRM',
    module: 1,
    category_id: 11,
    category: '销售管理',
    table: 'c_order',
    label: '销售订单',
    aliasname: 'xsdd',
  },
  {
    subsystem_id: 2,
    subsystem: '系统',
    module: 2,
    category_id: 20,
    category: '基础设置',
    table: 'sys_user',
    label: '用户管理',
  },
]

afterEach(() => {
  app?.unmount()
  host?.remove()
  app = undefined
  host = undefined
})

async function mountPalette(
  options: {
    open?: boolean
    canStudio?: boolean
    modules?: CommandPaletteModule[]
    menuItems?: MenuItem[]
  } = {},
) {
  const onNavigate = vi.fn<(target: CommandPaletteTarget) => void>()
  const onOpenStudio = vi.fn<() => void>()
  const onUpdateOpen = vi.fn<(value: boolean) => void>()
  const state = reactive({
    open: options.open,
    canStudio: options.canStudio ?? false,
    modules: options.modules ?? sampleModules,
    menuItems: options.menuItems ?? sampleMenuItems,
  })

  host = document.createElement('div')
  document.body.append(host)

  app = createApp(() =>
    h(CommandPalette, {
      open: state.open,
      canStudio: state.canStudio,
      modules: state.modules,
      menuItems: state.menuItems,
      'onUpdate:open': (value: boolean) => {
        onUpdateOpen(value)
        if (state.open !== undefined) state.open = value
      },
      onNavigate,
      onOpenStudio,
    }),
  ).use(ArcoVue)

  app.mount(host)
  await nextTick()
  return { state, onNavigate, onOpenStudio, onUpdateOpen }
}

describe('CommandPalette', () => {
  it('opens on Ctrl+K / Meta+K and closes on Escape', async () => {
    const { onUpdateOpen } = await mountPalette()
    expect(host?.querySelector('[role="dialog"]')).toBeNull()

    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, cancelable: true }),
    )
    await nextTick()
    expect(host?.querySelector('[role="dialog"]')).not.toBeNull()
    expect(onUpdateOpen).toHaveBeenLastCalledWith(true)

    const input = host?.querySelector<HTMLInputElement>('input[role="combobox"]')
    expect(input).not.toBeNull()
    input?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await nextTick()
    expect(host?.querySelector('[role="dialog"]')).toBeNull()
    expect(onUpdateOpen).toHaveBeenLastCalledWith(false)

    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'k', metaKey: true, cancelable: true }),
    )
    await nextTick()
    expect(host?.querySelector('[role="dialog"]')).not.toBeNull()
    expect(onUpdateOpen).toHaveBeenLastCalledWith(true)
  })

  it('fuzzy filters authorized menu items and excludes unauthorized entries', async () => {
    await mountPalette({ open: true, canStudio: false })

    const input = host!.querySelector<HTMLInputElement>('input[role="combobox"]')!
    input.value = 'ccst'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    const options = [...host!.querySelectorAll('[role="option"]')]
    expect(options).toHaveLength(1)
    expect(options[0]!.textContent).toContain('客户档案')
    expect(options[0]!.textContent).toContain('c_customer')

    input.value = 'xsdd'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    const aliasOptions = [...host!.querySelectorAll('[role="option"]')]
    expect(aliasOptions).toHaveLength(1)
    expect(aliasOptions[0]!.textContent).toContain('销售订单')

    input.value = 'sys_secret_table'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    expect(host!.querySelectorAll('[role="option"]')).toHaveLength(0)
    expect(host!.textContent).toContain('未找到匹配的已授权菜单或命令')
  })

  it('supports ArrowDown/ArrowUp/Enter keyboard navigation and emits navigate', async () => {
    const { onNavigate, onUpdateOpen } = await mountPalette({ open: true, canStudio: false })

    const input = host!.querySelector<HTMLInputElement>('input[role="combobox"]')!
    input.value = '订单'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    let options = [...host!.querySelectorAll('[role="option"]')]
    expect(options).toHaveLength(1)
    expect(options[0]!.getAttribute('aria-selected')).toBe('true')

    input.value = ''
    input.dispatchEvent(new Event('input'))
    await nextTick()

    options = [...host!.querySelectorAll('[role="option"]')]
    expect(options.length).toBeGreaterThanOrEqual(4)
    expect(options[0]!.textContent).toContain('工作首页')
    expect(options[0]!.getAttribute('aria-selected')).toBe('true')

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }))
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }))
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }))
    await nextTick()

    expect(options[3]!.textContent).toContain('客户档案')
    expect(options[3]!.getAttribute('aria-selected')).toBe('true')

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', cancelable: true }))
    await nextTick()
    expect(options[2]!.textContent).toContain('系统管理')
    expect(options[2]!.getAttribute('aria-selected')).toBe('true')

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }))
    await nextTick()
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }))
    await nextTick()

    expect(onNavigate).toHaveBeenCalledTimes(1)
    expect(onNavigate).toHaveBeenCalledWith({
      kind: 'menu',
      item: sampleMenuItems[0],
      table: 'c_customer',
      label: '客户档案',
      module: 1,
    })
    expect(onUpdateOpen).toHaveBeenLastCalledWith(false)
    expect(host?.querySelector('[role="dialog"]')).toBeNull()
  })

  it('shows quick command 进入 Studio only when canStudio is true and emits openStudio', async () => {
    const { state, onOpenStudio, onNavigate } = await mountPalette({ open: true, canStudio: false })

    expect(host!.textContent).toContain('工作首页')
    expect(host!.textContent).not.toContain('进入 Studio')

    state.canStudio = true
    await nextTick()
    expect(host!.textContent).toContain('进入 Studio')

    const input = host!.querySelector<HTMLInputElement>('input[role="combobox"]')!
    input.value = 'studio'
    input.dispatchEvent(new Event('input'))
    await nextTick()

    const options = [...host!.querySelectorAll('[role="option"]')]
    expect(options).toHaveLength(1)
    expect(options[0]!.textContent).toContain('进入 Studio')

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }))
    await nextTick()
    expect(onOpenStudio).toHaveBeenCalledTimes(1)

    state.open = true
    await nextTick()
    const homeInput = host!.querySelector<HTMLInputElement>('input[role="combobox"]')!
    homeInput.value = '工作首页'
    homeInput.dispatchEvent(new Event('input'))
    await nextTick()
    homeInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }))
    await nextTick()
    expect(onNavigate).toHaveBeenCalledWith({ kind: 'home', label: '工作首页' })
  })
})
