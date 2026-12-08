import { computed, ref } from 'vue'
import type { Layout, Model, ViewColumn } from '../api'
import { Message } from '../components/common/messages'
export type ViewTag = 'd' | 'f' | 'o'
export type ViewEntry = { c: string; d: string; t?: boolean }
export const viewLists: { tag: ViewTag; title: string }[] = [
  { tag: 'd', title: '列表显示字段' },
  { tag: 'f', title: '条件过滤字段' },
  { tag: 'o', title: '排序字段' },
]
export const WELCOME =
  '点击树上的字段节点，将立刻添加到右边当前选中的列表栏中，放置在列表选中条目的下方'

export function useViewDefinition(model: () => Model, initial: () => Layout | undefined) {
  /** qd._qdf: the template being edited; id 0 is the standard view (原 -1). */
  const qdf = ref<{ id: number; name: string; d: ViewEntry[]; f: ViewEntry[]; o: ViewEntry[] }>({
    id: 0,
    name: '',
    d: [],
    f: [],
    o: [],
  })
  const template = ref(0)
  const defquery = ref(false)
  const current = ref<ViewTag>('d')
  const picked = ref<Record<ViewTag, number[]>>({ d: [], f: [], o: [] })
  const column = ref<ViewColumn>()
  const info = ref('')
  let infoTimer: ReturnType<typeof setTimeout> | undefined

  const templates = computed(() => [
    ...model().layouts.filter((l) => l.id !== 0),
    ...model().layouts.filter((l) => l.id === 0),
  ])
  const tableName = computed(() => model().name.toUpperCase())

  function say(message: string) {
    clearTimeout(infoTimer)
    info.value = message
    infoTimer = setTimeout(() => (info.value = ''), 10000)
  }
  function load(layout?: Layout) {
    const field = (key?: string) => model().fields.find((f) => f.key === key)
    const label = (c: string, d?: string, key?: string) => d || field(key)?.label || c
    qdf.value = {
      id: layout?.id ?? 0,
      name: layout?.name ?? 'DEFAULT',
      d: (layout?.selections ?? []).map((s) => ({ c: s.c, d: label(s.c, s.d, s.key) })),
      f: (layout?.conditions ?? []).map((s) => ({ c: s.c, d: label(s.c, s.d, s.key) })),
      o: (layout?.orders ?? []).map((o) => ({
        c: o.c,
        d: label(
          o.c,
          model().fields.find((f) => tableName.value + '.' + f.original === o.c)?.label,
        ),
        t: o.t !== false,
      })),
    }
    template.value = qdf.value.id
    defquery.value =
      (model().default_source === 'system' && model().default_layout === qdf.value.id) ||
      templates.value.length === 1
    picked.value = { d: qdf.value.d.length ? [0] : [], f: [], o: [] }
    current.value = 'd'
    say(WELCOME)
  }

  /** qd.setColumn: remember the node and add it to the current list. */
  function setColumn(node: ViewColumn) {
    column.value = node
    addColumn(current.value)
  }

  function titleOf(tag: ViewTag) {
    return viewLists.find((l) => l.tag === tag)!.title
  }
  function setCurrentList(tag: ViewTag) {
    current.value = tag
    for (const other of ['d', 'f', 'o'] as ViewTag[]) if (other !== tag) picked.value[other] = []
    say(`点击树节点将直接添加到当前选中列表(${titleOf(tag)})`)
  }
  /** qd.addColumn: below the selected entry (or at the end); no duplicates. */
  function addColumn(tag: ViewTag) {
    const col = column.value
    if (!col) {
      Message.warning('请选择字段')
      return
    }
    const list = qdf.value[tag]
    const existing = list.findIndex((e) => e.c === col.c)
    if (existing >= 0) {
      picked.value[tag] = [existing]
      say(`字段已经在当前选中的列表(${titleOf(tag)})当中了`)
      return
    }
    const selected = picked.value[tag]
    const position = (selected.length ? Math.min(...selected) : list.length - 1) + 1
    list.splice(position, 0, { c: col.c, d: col.d, ...(tag === 'o' ? { t: true } : {}) })
    picked.value[tag] = [position]
    say(`字段(${col.d})已添加到列表(${titleOf(tag)})`)
  }
  function removeColumn(tag: ViewTag) {
    const selected = new Set(picked.value[tag])
    qdf.value[tag] = qdf.value[tag].filter((_, i) => !selected.has(i))
    picked.value[tag] = []
  }
  function move(tag: ViewTag, step: -1 | 1) {
    const list = qdf.value[tag]
    const selected = [...picked.value[tag]].sort((a, b) => (step < 0 ? a - b : b - a))
    const moved: number[] = []
    for (const i of selected) {
      const j = i + step
      if (j < 0 || j >= list.length || moved.includes(j)) {
        moved.push(i)
        continue
      }
      ;[list[i], list[j]] = [list[j]!, list[i]!]
      moved.push(j)
    }
    picked.value[tag] = moved
  }
  /** qd.chkasc: reverse the order direction of the selected sort fields. */
  function reverse() {
    for (const i of picked.value.o) {
      const e = qdf.value.o[i]
      if (e) e.t = e.t === false
    }
  }

  /* 编辑字段 (dlg_clink): 字段引用 / 描述. */
  const editOpen = ref(false)
  const edit = ref({ tag: 'd' as ViewTag, index: -1, c: '', d: '' })
  function editColumn(tag: ViewTag) {
    const index = picked.value[tag][0]
    const e = index === undefined ? undefined : qdf.value[tag][index]
    if (!e) {
      Message.warning('请选择字段')
      return
    }
    edit.value = { tag, index: index!, c: e.c, d: e.d }
    editOpen.value = true
  }
  function saveColumn(value: { c: string; d: string }) {
    edit.value.c = value.c
    edit.value.d = value.d
    if (!edit.value.c.trim()) return Message.warning('字段引用不能为空!')
    if (!edit.value.d.trim()) return Message.warning('描述不能为空!')
    const e = qdf.value[edit.value.tag][edit.value.index]!
    e.c = edit.value.c.trim()
    e.d = edit.value.d.trim()
    editOpen.value = false
  }

  function complete() {
    if (!qdf.value.d.length) {
      Message.warning('请输入至少一个列表字段')
      return false
    }
    if (!qdf.value.f.length) {
      Message.warning('请输入至少一个条件字段')
      return false
    }
    return true
  }
  function view(name: string, shared = false): Layout {
    const items = (list: ViewEntry[]) => list.map((e) => ({ c: e.c, d: e.d, key: '' }))
    return {
      id: qdf.value.id,
      name,
      shared,
      defaults: initial()?.id === qdf.value.id ? initial()?.defaults : undefined,
      selections: items(qdf.value.d),
      conditions: items(qdf.value.f),
      orders: qdf.value.o.map((e) => ({ c: e.c, t: e.t !== false })),
    }
  }

  return {
    lists: viewLists,
    qdf,
    template,
    defquery,
    current,
    picked,
    info,
    templates,
    say,
    load,
    setColumn,
    setCurrentList,
    addColumn,
    removeColumn,
    move,
    reverse,
    editOpen,
    edit,
    editColumn,
    saveColumn,
    complete,
    view,
  }
}
