import { shallowRef, type Ref } from 'vue'
import { pivotInsertionIndex, type PivotAxis } from './reportPivot'

type Drop = { axis: PivotAxis; before?: number }
type Drag = { field: number; x: number; y: number; drop?: Drop; invalid: boolean }

export function usePivotDrag(
  root: Ref<HTMLElement | undefined>,
  allowed: (field: number, axis: PivotAxis) => boolean,
  place: (field: number, axis: PivotAxis, before?: number) => void,
  reject: () => void,
) {
  const drag = shallowRef<Drag>()
  let pointer: { id: number; field: number; x: number; y: number } | undefined

  function start(event: PointerEvent, field: number) {
    if (pointer || event.button !== 0 || !event.isPrimary) return
    const handle = event.currentTarget as HTMLElement
    pointer = { id: event.pointerId, field, x: event.clientX, y: event.clientY }
    handle.setPointerCapture(event.pointerId)
  }

  function update(event: PointerEvent) {
    if (pointer?.id !== event.pointerId) return
    const { clientX: x, clientY: y } = event
    if (!drag.value && Math.hypot(x - pointer.x, y - pointer.y) < 5) return
    const target = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-pivot-drop]')
    const axis =
      target && root.value?.contains(target) ? (target.dataset.pivotDrop as PivotAxis) : undefined
    const valid = axis && allowed(pointer.field, axis)
    let drop: Drop | undefined
    if (valid) {
      const items = [...target!.querySelectorAll<HTMLElement>('[data-pivot-slot]')]
      const index = pivotInsertionIndex(
        items.map((item) => item.getBoundingClientRect()),
        x,
      )
      const before = items[index]?.dataset.pivotSlot
      drop = { axis, before: before === undefined ? undefined : Number(before) }
    }
    drag.value = { field: pointer.field, x, y, drop, invalid: !!axis && !valid }
  }

  function cancel() {
    pointer = undefined
    drag.value = undefined
  }

  function finish(event: PointerEvent) {
    if (pointer?.id !== event.pointerId) return
    update(event)
    const current = drag.value
    cancel()
    if (current?.drop) place(current.field, current.drop.axis, current.drop.before)
    else if (current?.invalid) reject()
  }

  return { drag, start, update, cancel, finish }
}
