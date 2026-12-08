import { computed, onUnmounted, ref, watch, type Ref } from 'vue'

/** Rows of conditions shown before “更多条件” (user request 2026-11-13). */
export const VISIBLE_CONDITION_ROWS = 3

/** A condition counts as filled when it would narrow the query. */
export function hasConditionValue(value: unknown): boolean {
  if (value == null || value === '' || value === false) return false
  if (Array.isArray(value)) return value.some(hasConditionValue)
  if (typeof value === 'object')
    return Object.values(value as Record<string, unknown>).some(hasConditionValue)
  return true
}

/**
 * The list query form and the lookup query form show the first three rows of conditions;
 * the rest open with “更多条件”. The row width is read from the rendered grid, so it follows
 * the responsive column count (4 / 2 / 1 in the list, 3 in the lookup). A hidden condition
 * that holds a value keeps the form open, so no applied condition is out of sight.
 */
export function useConditionRows(
  form: Ref<HTMLElement | undefined>,
  keys: () => string[],
  values: () => Record<string, unknown>,
  fallbackColumns: number,
) {
  const columns = ref(fallbackColumns)
  const expanded = ref(false)
  let observer: ResizeObserver | undefined
  function measure() {
    const el = form.value
    if (!el) return
    const template = getComputedStyle(el).gridTemplateColumns
    const count = template && template !== 'none' ? template.trim().split(/\s+/).length : 0
    if (count > 0) columns.value = count
  }
  // The lookup dialog renders its body later than the component mounts.
  watch(
    form,
    (el) => {
      observer?.disconnect()
      if (!el) return
      measure()
      if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(measure)
        observer.observe(el)
      }
    },
    { immediate: true, flush: 'post' },
  )
  onUnmounted(() => observer?.disconnect())
  const limit = computed(() => columns.value * VISIBLE_CONDITION_ROWS)
  const overflow = computed(() => keys().length > limit.value)
  const hiddenFilled = computed(() =>
    keys()
      .slice(limit.value)
      .some((key) => hasConditionValue(values()[key])),
  )
  const open = computed(() => expanded.value || hiddenFilled.value)
  /** Whether the condition at this position is shown. */
  const shown = (index: number) => open.value || index < limit.value
  function toggle() {
    expanded.value = !open.value
  }
  return { overflow, open, shown, toggle, hiddenFilled, measure }
}
