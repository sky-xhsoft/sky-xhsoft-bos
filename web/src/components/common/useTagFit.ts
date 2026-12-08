import { onMounted, onUnmounted, ref, watch, nextTick, type Ref } from 'vue'

// Reserve the folding counter before fitting labels; never squeeze the +N marker.
export function fittingTags(width: number, widths: number[], counter: number, gap = 4, max = 2) {
  let used = 0
  let count = 0
  for (const size of widths.slice(0, max)) {
    const next = used + (count ? gap : 0) + size
    const reserve = count + 1 < widths.length ? gap + counter : 0
    if (next + reserve > width) break
    used = next
    count++
  }
  return count
}
export function useTagFit(host: Ref<HTMLElement | undefined>, labels: Ref<string[]>, reserve = 32) {
  const count = ref(2)
  let observer: ResizeObserver | undefined
  function measure() {
    const el = host.value
    if (!el || !el.clientWidth) return
    const probe = document.createElement('span')
    probe.className = 'tag-measure'
    probe.style.font = getComputedStyle(el).font
    el.append(probe)
    const textWidth = (text: string) => {
      probe.textContent = text
      return probe.getBoundingClientRect().width
    }
    const widths = labels.value.map((label) => textWidth(label) + 28)
    const counter = textWidth('+' + labels.value.length) + 12
    count.value = fittingTags(el.clientWidth - reserve, widths, counter)
    probe.remove()
  }
  onMounted(() => {
    observer = new ResizeObserver(measure)
    if (host.value) observer.observe(host.value)
    measure()
  })
  watch(
    labels,
    async () => {
      await nextTick()
      measure()
    },
    { deep: true },
  )
  onUnmounted(() => observer?.disconnect())
  return count
}
