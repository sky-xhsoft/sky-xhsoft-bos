import { computed, ref } from 'vue'
import { api, type ViewColumn } from '../api'
export type ViewColumnNode = ViewColumn & {
  children?: ViewColumnNode[]
  open?: boolean
  loading?: boolean
}

export function useViewColumnTree(modelName: () => string, say: (message: string) => void) {
  const tableName = computed(() => modelName().toUpperCase())
  const tree = ref<ViewColumnNode[]>([])
  const treeOpen = ref(true)
  const treeError = ref('')
  async function columns(path = '') {
    return api<ViewColumn[]>(
      `/views/${modelName()}/columns${path ? '?path=' + encodeURIComponent(path) : ''}`,
    )
  }
  async function loadTree() {
    treeError.value = ''
    try {
      tree.value = await columns()
    } catch (e) {
      treeError.value = (e as Error).message
    }
  }
  /** Visible tree rows, depth-first, any depth. */
  const rows = computed(() => {
    const out: { node: ViewColumnNode; depth: number }[] = []
    const walk = (nodes: ViewColumnNode[], depth: number) => {
      for (const node of nodes) {
        out.push({ node, depth })
        if (node.open && node.children) walk(node.children, depth + 1)
      }
    }
    walk(tree.value, 0)
    return out
  })
  async function toggle(node: ViewColumnNode) {
    node.open = !node.open
    if (!node.open || node.children) return
    node.loading = true
    try {
      node.children = await columns(node.c.slice(tableName.value.length + 1))
    } catch (e) {
      node.open = false
      say((e as Error).message)
    } finally {
      node.loading = false
    }
  }
  return { tree, treeOpen, treeError, rows, loadTree, toggle }
}
