import { expect, it } from 'vitest'
import { menuGroups } from '../catalog/navigation'
import type { MenuItem } from '../../api'
it('F020 sorts mixed action/table leaves and retains a fully empty category', () => {
  const base = {
    subsystem_id: 1,
    subsystem: '系统管理',
    module: 1,
    category_id: 100,
    category: '元数据层',
  }
  const items: MenuItem[] = [
    { ...base, table: 'sys_table', label: '表', order: 20, accordion_id: 10 },
    { ...base, table: 'f_action_5', label: '动作', order: 5, accordion_id: 10 },
  ]
  const groups = menuGroups(items, [
    { id: 10, category_id: 100, name: '混排', order: 1 },
    {
      id: 11,
      category_id: 101,
      name: '空组',
      order: 2,
      subsystem_id: 1,
      subsystem: '系统管理',
      category: '空类别',
      module: 1,
    },
  ])
  expect(groups[0]!.items[0]!.children!.map((v) => v.table)).toEqual(['f_action_5', 'sys_table'])
  expect(groups[1]!.label).toBe('空类别')
  expect(groups[1]!.items[0]!.children).toEqual([])
})
