import type { Model, Row, TreeConfig } from '../../api'

export interface TreeNode {
  row: Row
  children: TreeNode[]
  summary: boolean
}

/** Only the returned, authorized result participates. Missing parents become roots.
 * Break a cycle deterministically at the first repeated parent; never lose a row. */
export function buildTree(rows: Row[], config: TreeConfig): TreeNode[] {
  const nodes = new Map<number, TreeNode>()
  for (const row of rows)
    nodes.set(row.id, { row, children: [], summary: row[config.summary] === 'Y' })
  const parents = new Map<number, number>()
  for (const row of rows) {
    const parent = Number(row[config.parent])
    if (parent !== row.id && nodes.has(parent)) parents.set(row.id, parent)
  }
  const done = new Set<number>()
  for (const row of rows) {
    const path = new Set<number>()
    let id: number | undefined = row.id
    while (id !== undefined && !done.has(id)) {
      if (path.has(id)) {
        parents.delete(id)
        break
      }
      path.add(id)
      id = parents.get(id)
    }
    for (const visited of path) done.add(visited)
  }
  const roots: TreeNode[] = []
  for (const node of nodes.values()) {
    const parent = parents.get(node.row.id)
    if (parent === undefined) roots.push(node)
    else nodes.get(parent)!.children.push(node)
  }
  return roots
}

/** Iterative traversal also handles deep legacy trees without blowing the stack. */
export function flattenTree(roots: TreeNode[], expanded?: ReadonlySet<number>) {
  const output: { node: TreeNode; depth: number }[] = []
  const stack = roots.map((node) => ({ node, depth: 0 })).reverse()
  while (stack.length) {
    const item = stack.pop()!
    output.push(item)
    if (!expanded || expanded.has(item.node.row.id))
      for (let i = item.node.children.length - 1; i >= 0; i--)
        stack.push({ node: item.node.children[i]!, depth: item.depth + 1 })
  }
  return output
}

/** Metadata can be readable in one list scene but not the other. */
export function listTree(model: Model | undefined, compact = false) {
  const tree = model?.tree
  if (!tree) return undefined
  const scene = compact ? 5 : 4
  return [tree.parent, tree.summary].every((key) =>
    model.fields.some((field) => field.key === key && field.mask[scene] === '1'),
  )
    ? tree
    : undefined
}
