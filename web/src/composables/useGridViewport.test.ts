import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, ref, type App } from 'vue'
import { useGridViewport } from './useGridViewport'
let app: App
let host: HTMLElement
let measure!: () => void
const observe = vi.fn(),
  disconnect = vi.fn()
let changed!: ResizeObserverCallback
function mount(compact: boolean) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: ResizeObserverCallback) {
        changed = callback
      }
      observe = observe
      disconnect = disconnect
    },
  )
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup() {
      const container = ref<HTMLElement>()
      measure = useGridViewport(container, () => compact).measureChrome
      return () =>
        h('div', { ref: container }, [
          h('div', { class: 'ag-header' }),
          h('div', {
            class: 'ag-root-wrapper',
            style: { borderTop: '1px solid', borderBottom: '2px solid' },
          }),
          h('div', { class: 'ag-body-horizontal-scroll' }),
        ])
    },
  })
  app.mount(host)
}
afterEach(() => {
  app?.unmount()
  host?.remove()
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})
it('measures compact chrome, updates on resize and disconnects at unmount', () => {
  mount(true)
  const header = host.querySelector<HTMLElement>('.ag-header')!,
    scrollbar = host.querySelector<HTMLElement>('.ag-body-horizontal-scroll')!
  vi.spyOn(header, 'getBoundingClientRect').mockReturnValue({ height: 32 } as DOMRect)
  vi.spyOn(scrollbar, 'getBoundingClientRect').mockReturnValue({ height: 14 } as DOMRect)
  measure()
  const container = host.firstElementChild as HTMLElement
  expect(container.style.getPropertyValue('--child-grid-header')).toBe('32px')
  expect(container.style.getPropertyValue('--child-grid-borders')).toBe('3px')
  expect(container.style.getPropertyValue('--child-grid-scrollbar')).toBe('14px')
  expect(observe.mock.calls.map(([el]) => el)).toEqual([header, scrollbar])
  vi.mocked(header.getBoundingClientRect).mockReturnValue({ height: 40 } as DOMRect)
  changed([], {} as ResizeObserver)
  expect(container.style.getPropertyValue('--child-grid-header')).toBe('40px')
  app.unmount()
  expect(disconnect).toHaveBeenCalledOnce()
})
it('does not observe ordinary grids', () => {
  mount(false)
  measure()
  expect(observe).not.toHaveBeenCalled()
})

it('does not measure incomplete compact chrome', () => {
  mount(true)
  host.querySelector('.ag-header')!.remove()
  measure()
  expect(observe).not.toHaveBeenCalled()
  expect(
    (host.firstElementChild as HTMLElement).style.getPropertyValue('--child-grid-header'),
  ).toBe('')
})
