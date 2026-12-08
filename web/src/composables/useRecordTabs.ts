import type { RecordCounts } from '../api/screens'
import { useLatestRequest } from './useLatestRequest'
import { computed, ref, watch, type Ref } from 'vue'
import { api, type Model, type Tab } from '../api'

/** Legacy Y/N/B/NP/NS describe editors, not placement. Only DISPLAYMODE=I embeds. */
export function useChildTabPlacement(tabs: Ref<Tab[]>) {
  return {
    inlineTabs: computed(() => tabs.value.filter((tab) => tab.display_mode === 'I')),
    standaloneTabs: computed(() => tabs.value.filter((tab) => tab.display_mode !== 'I')),
  }
}

/**
 * Child tabs shown for one master record (UserWebImpl.constructTabs): tabs whose
 * SYS_REFBYTABLE.FILTER the record does not match are left out. Without filters no request
 * is made; before the server answers (or for a new record) filtered tabs stay hidden.
 */
export function useRecordTabs(
  model: Ref<Model | undefined>,
  id: () => number | undefined,
  counts?: Ref<Record<string, number>>,
) {
  const tabs = ref<Tab[]>([])
  let request = 0
  const reads = useLatestRequest()
  watch(
    [() => model.value, id],
    async ([m, recordID]) => {
      const current = ++request
      const signal = reads.start()
      if (counts) counts.value = {}
      const all = m?.tabs ?? []
      const unfiltered = all.filter((t) => !t.filter)
      tabs.value = unfiltered
      if (!m || (!counts && unfiltered.length === all.length) || !all.length || !recordID) {
        tabs.value = all.length === unfiltered.length ? all : unfiltered
        return
      }
      try {
        const shown = await api<RecordCounts>(
          counts ? `/data/${m.name}/${recordID}/counts` : `/meta/${m.name}/tabs?id=${recordID}`,
          'GET',
          undefined,
          { signal },
        )
        if (!signal.aborted && current === request) {
          if (counts) counts.value = shown.counts
          tabs.value = all.filter((t) => shown.tabs.includes(t.table))
        }
      } catch {
        if (!signal.aborted && current === request) tabs.value = unfiltered
      }
    },
    { immediate: true },
  )
  return tabs
}
