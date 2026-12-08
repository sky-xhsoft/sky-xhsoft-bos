import Arco from '@arco-design/web-vue'
import { expect, it, vi } from 'vitest'
import { createApp, h } from 'vue'
import PivotMemberFilter from './PivotMemberFilter.vue'
import { pivotMembers } from './reportPivot'

vi.mock('./reportPivot', async (original) => ({
  ...(await original<object>()),
  pivotMembers: vi.fn(),
}))

it('loads an unsearched member list on open and applies an inverted selection', async () => {
  vi.mocked(pivotMembers).mockResolvedValueOnce({ items: ['数学', '语文'], more: false })
  vi.mocked(pivotMembers).mockResolvedValueOnce({ items: ['数学'], more: false })
  const change = vi.fn()
  const host = document.createElement('div')
  document.body.append(host)
  const app = createApp(() =>
    h(PivotMemberFilter, {
      id: 179401,
      run: '42',
      field: 179422,
      selection: { exclude: false, values: ['数学'] },
      onChange: change,
    }),
  ).use(Arco)
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('语文'))
    expect(pivotMembers).toHaveBeenCalledWith(179401, '42', 179422, '', expect.any(AbortSignal))
    const search = host.querySelector<HTMLInputElement>('input[placeholder="搜索成员"]')!
    search.value = '数'
    search.dispatchEvent(new Event('input', { bubbles: true }))
    await vi.waitFor(() => expect(host.textContent).not.toContain('语文'))
    expect(pivotMembers).toHaveBeenLastCalledWith(
      179401,
      '42',
      179422,
      '数',
      expect.any(AbortSignal),
    )
    const press = (label: string) =>
      Array.from(host.querySelectorAll('button'))
        .find((button) => button.textContent?.trim() === label)!
        .click()
    press('反选')
    await vi.waitFor(() => expect(host.textContent).toContain('排除 1 项'))
    press('应用筛选')
    expect(change).toHaveBeenCalledWith({ exclude: true, values: ['数学'] })
  } finally {
    app.unmount()
    host.remove()
    vi.resetAllMocks()
  }
})
