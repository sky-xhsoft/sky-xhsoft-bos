import { onUnmounted, watch, type Ref } from 'vue'

/**
 * Drag across rows to select them (the original jQuery UI selectable on list grids:
 * filter tr, cancel on inputs / links / checkboxes; a drag over two or more rows checks them).
 * `onRange` receives the dragged row indexes in display order.
 */
export function useDragSelect(
  host: Ref<HTMLElement | undefined>,
  rowSelector: string,
  onRange: (indexes: number[]) => void,
  indexOf: (row: HTMLElement, rows: HTMLElement[]) => number = (row, rows) => rows.indexOf(row),
) {
  let anchor = -1
  let last = -1
  function rowAt(target: EventTarget | null) {
    const el = target instanceof Element ? target.closest<HTMLElement>(rowSelector) : null
    if (!el || !host.value?.contains(el)) return undefined
    const rows = [...host.value.querySelectorAll<HTMLElement>(rowSelector)]
    const index = indexOf(el, rows)
    return index >= 0 ? index : undefined
  }
  function down(event: MouseEvent) {
    if (event.button !== 0) return
    if (
      (event.target as Element).closest(
        'input, textarea, select, button, a, label, .arco-checkbox, .ag-checkbox-input-wrapper',
      )
    )
      return
    anchor = rowAt(event.target) ?? -1
    last = anchor
  }
  function move(event: MouseEvent) {
    if (anchor < 0 || !(event.buttons & 1)) return
    const index = rowAt(event.target)
    if (index !== undefined) last = index
  }
  function up() {
    if (anchor >= 0 && last >= 0 && last !== anchor) {
      const [from, to] = anchor < last ? [anchor, last] : [last, anchor]
      onRange(Array.from({ length: to - from + 1 }, (_, i) => from + i))
      window.getSelection()?.removeAllRanges()
    }
    anchor = last = -1
  }
  // The host may appear later (dialogs render on demand), so follow the element.
  watch(
    host,
    (el, old) => {
      old?.removeEventListener('mousedown', down)
      old?.removeEventListener('mouseover', move)
      el?.addEventListener('mousedown', down)
      el?.addEventListener('mouseover', move)
    },
    { immediate: true, flush: 'post' },
  )
  window.addEventListener('mouseup', up)
  onUnmounted(() => {
    host.value?.removeEventListener('mousedown', down)
    host.value?.removeEventListener('mouseover', move)
    window.removeEventListener('mouseup', up)
  })
}
