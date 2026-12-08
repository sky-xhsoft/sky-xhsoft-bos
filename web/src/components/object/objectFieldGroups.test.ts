import { expect, it } from 'vitest'
import type { Field } from '../../api'
import { objectFieldGroups } from './objectFieldGroups'

function field(values: Partial<Field>): Field {
  return {
    id: 1,
    key: 'description',
    original: 'DESCRIPTION',
    label: '说明',
    type: 'text',
    mask: '1111111111',
    modifiable: true,
    obtain: 'byPage',
    physical: true,
    required: false,
    default: null,
    ...values,
  }
}

// H11c: SYS_OBJUICONF keeps the legacy virtual column 刷新缓存 followed by a 分隔
// placeholder (blank since 1054); the toolbar's config-cache button replaces it.
it('drops sections whose only fields are blank placeholders', () => {
  const groups = objectFieldGroups([
    field({ key: 'name', original: 'NAME', label: '名称' }),
    field({ key: 'cache', original: '(SYS_OBJUICONF.ID+11)', label: '刷新缓存', physical: false }),
    field({
      key: 'gap',
      original: '(SYS_OBJUICONF.ID+12)',
      label: '分隔',
      physical: false,
      display_type: 'blank',
    }),
    field({
      key: 'notes',
      original: '(SYS_OBJUICONF.ID+13)',
      label: '附加',
      physical: false,
      display_type: 'hr',
    }),
    field({ key: 'gap2', display_type: 'blank' }),
    field({ key: 'remark', original: 'REMARK', label: '备注' }),
  ])
  expect(groups.map((g) => g.title)).toEqual(['基本信息', '附加'])
  expect(groups[1]!.fields.map((f) => f.key)).toEqual(['gap2', 'remark'])
})
