import { describe, expect, it } from 'vitest'
import { menuGroups } from './navigation'
import { referenceParams, referenceRowLabel, referenceText } from './references'
import type { Field, MenuItem, Model } from '../../api'

describe('B mixed shell navigation', () => {
  it('merges same-module captions from A/C categories without losing leaves or nested groups', () => {
    const base = { module: 1, subsystem_id: 1, subsystem: '系统管理', category: '其他相关' }
    const groups = menuGroups(
      [
        { ...base, category_id: 150099, table: 'sys_dw_tools', label: '工具箱', order: 60 },
        {
          ...base,
          category_id: 120002,
          table: 'sys_option',
          label: '本人选项',
          order: 10,
          accordion_id: 88,
        },
        {
          ...base,
          module: 2,
          subsystem_id: 2,
          category_id: 20,
          table: 'workflow',
          label: '工作流',
        },
      ],
      [
        { ...base, category_id: 120002, id: 88, name: '个人设置', order: 20 },
        { ...base, category_id: 120003, id: 89, name: '空分类', order: 30 },
      ],
    )
    expect(groups).toHaveLength(2)
    expect(groups[0]!.label).toBe('其他相关')
    expect(groups[0]!.aliases).toEqual(['1-150099', '1-120002', '1-120003'])
    expect(groups[0]!.items.map((n) => n.key)).toEqual([
      'accordion-88',
      'accordion-89',
      'sys_dw_tools',
    ])
    expect(groups[0]!.items[0]!.children?.map((n) => n.table)).toEqual(['sys_option'])
    expect(groups[0]!.items[1]!.children).toEqual([])
    expect(groups[1]!.items[0]!.item?.table).toBe('workflow')
  })
  it('mixes direct leaves and accordions by order, keeps empty groups and ignores foreign categories', () => {
    const base = {
      module: 1,
      subsystem_id: 1,
      subsystem: '系统',
      category_id: 10,
      category: '定义',
    }
    const leaves: MenuItem[] = [
      { ...base, table: 'a', label: 'A', order: 20 },
      { ...base, table: 'b', label: 'B', order: 1, accordion_id: 50 },
      { ...base, table: 'c', label: 'C', order: 5, accordion_id: 99 },
    ]
    const groups = menuGroups(leaves, [
      { id: 50, category_id: 10, name: '折叠', order: 10 },
      { id: 51, category_id: 10, name: '空分类', order: 30 },
      { id: 99, category_id: 11, name: '另一类别', order: 1 },
    ])
    expect(groups).toHaveLength(1)
    expect(groups[0]!.items.map((n) => n.key)).toEqual(['c', 'accordion-50', 'a', 'accordion-51'])
    expect(groups[0]!.items[1]!.children?.map((n) => n.table)).toEqual(['b'])
    expect(groups[0]!.items[3]!.children).toEqual([])
  })
  it('encodes dynamic values and distinguishes AK from non-unique DK', () => {
    const field = {
      source_table: 'sys_columnsgrade',
      key: 'sys_column_id',
      reference_parent: 'sys_table_id',
    } as Field
    const params = new URLSearchParams(
      referenceParams(field, { id: 40, sys_table_id: { ids: [10010] } }).slice(1),
    )
    expect(params.get('source_id')).toBe('40')
    expect(JSON.parse(params.get('record')!)).toEqual({ sys_table_id: 10010 })
    const missing = new URLSearchParams(
      referenceParams(field, { sys_table_id: { ids: [1, 2] } }).slice(1),
    )
    expect(JSON.parse(missing.get('record')!)).toEqual({ sys_table_id: null })
    expect(referenceText({ id: 1, ak: 'A', label: '说明' })).toBe('A · 说明')
    expect(referenceText({ id: 2, ak: 'B', label: '说明' })).toBe('B · 说明')
  })
  it('prefers a readable DK, falls back for empty DK and never reveals a hidden DK', () => {
    const model = {
      name: 'sys_users',
      dk: 'description',
      fields: [
        { key: 'description', mask: '0010111111' },
        { key: 'truename', mask: '0010111111' },
      ],
    } as Model
    const row = { id: 1, description: '', truename: '系统管理员', _reference_label: '系统管理员' }
    expect(referenceRowLabel(model, row)).toBe('系统管理员')
    expect(
      referenceRowLabel(model, { ...row, description: '显示名', _reference_label: '显示名' }),
    ).toBe('显示名')
    model.fields[0]!.mask = '0000000000'
    expect(referenceRowLabel(model, { ...row, description: '隐藏描述' })).toBe('系统管理员')
    model.fields = model.fields.filter((field) => field.key !== 'description')
    expect(referenceRowLabel(model, { ...row, _reference_label: '1' })).toBe('1')
  })
  it('keeps C instance and message fallback labels within the readable field set', () => {
    const model = {
      name: 'sys_pinstance',
      fields: [{ key: 'record_no', mask: '0010111111' }],
    } as Model
    expect(
      referenceRowLabel(model, { id: 1, record_no: 'TASK-1', _reference_label: 'TASK-1' }),
    ).toBe('TASK-1')
    model.fields = []
    expect(referenceRowLabel(model, { id: 1, record_no: 'hidden' })).toBe('1')
    model.name = 'sys_message'
    model.fields = [{ key: 'subject', mask: '1111111111' }] as Field[]
    expect(
      referenceRowLabel(model, { id: 2, subject: '本地消息', _reference_label: '本地消息' }),
    ).toBe('本地消息')
  })
})

it('places a subsystem’s own menus and empty accordion groups under its top-level ID', () => {
  const subsystem = { module: 181800, subsystem_id: 181800, subsystem: '客户关系' }
  const groups = menuGroups(
    [
      {
        ...subsystem,
        category_id: 181901,
        category: '客户',
        table: 'demo_contact',
        label: '联系人',
      },
    ],
    [{ ...subsystem, id: 42, order: 1, category_id: 181903, category: '基础资料', name: '分组' }],
  )
  expect(groups.map(({ key, module }) => [key, module])).toEqual([
    ['181800-181901', 181800],
    ['181800-181903', 181800],
  ])
})

it('keeps report categories under their runtime module after the maintenance category moves', () => {
  const groups = menuGroups(
    [
      {
        subsystem_id: 1,
        module: 1,
        subsystem: '系统管理',
        category_id: 159,
        category: '报表分析',
        table: 're_v_cxtab',
        label: '报表模板',
      },
      ...(
        [
          ['ba_report_179401', '销售漏斗'],
          ['ba_report_179402', '成交分析'],
        ] as const
      ).map(([table, label]) => ({
        subsystem_id: 3,
        module: 3,
        subsystem: '统计中心',
        category_id: 1700179400,
        category: '销售分析',
        table,
        label,
      })),
    ],
    [],
  )

  expect(
    groups.map(({ module, label, items }) => [module, label, items.map((item) => item.key)]),
  ).toEqual([
    [1, '报表分析', ['re_v_cxtab']],
    [3, '销售分析', ['ba_report_179401', 'ba_report_179402']],
  ])
})
