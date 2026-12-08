import { onBeforeUnmount, type Ref } from 'vue'

/** Measure the compact grid chrome after AG Grid is ready; keep its original CSS sizing. */
export function useGridViewport(container: Ref<HTMLElement | undefined>, compact: () => boolean) {
  let chromeObserver: ResizeObserver | undefined
  function measureChrome() {
    const el = container.value
    if (!el || !compact()) return
    const header = el.querySelector<HTMLElement>('.ag-header')
    const wrapper = el.querySelector<HTMLElement>('.ag-root-wrapper')
    const scrollbar = el.querySelector<HTMLElement>('.ag-body-horizontal-scroll')
    if (!header || !wrapper || !scrollbar) return
    const measure = () => {
      const borders = getComputedStyle(wrapper)
      el.style.setProperty('--child-grid-header', `${header.getBoundingClientRect().height}px`)
      el.style.setProperty(
        '--child-grid-borders',
        `${parseFloat(borders.borderTopWidth) + parseFloat(borders.borderBottomWidth)}px`,
      )
      el.style.setProperty(
        '--child-grid-scrollbar',
        `${scrollbar.getBoundingClientRect().height}px`,
      )
    }
    measure()
    chromeObserver = new ResizeObserver(measure)
    chromeObserver.observe(header)
    chromeObserver.observe(scrollbar)
  }
  onBeforeUnmount(() => chromeObserver?.disconnect())
  return { measureChrome }
}
