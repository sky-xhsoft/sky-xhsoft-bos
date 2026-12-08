import type { Field, Model } from '../../api'

export function objectFieldGroups(fields: Field[], model?: Model) {
  const result: { key: string; title: string; fields: Field[] }[] = []
  let group = { key: 'basic', title: '基本信息', fields: [] as Field[] }
  result.push(group)
  for (const f of fields) {
    // DisplaySetting hr starts a titled section (object.jsp tabnav row). Columns without a
    // display type of their own (not from the original) keep the earlier rule: a virtual
    // non-reference column titles a section.
    const kind = f.display_type ?? ''
    const legacyHeader =
      ['', 'text'].includes(kind) && !f.physical && !f.reference && !f.original.includes(';')
    if (kind === 'hr' || legacyHeader) {
      // DISPLAY_PROPS.group_key names the section, e.g. "logs" joins the 日志 fields below.
      group = { key: f.display_props?.group_key ?? f.key, title: f.label, fields: [] }
      result.push(group)
      continue
    }
    if (kind === 'button') {
      if (f.action_id)
        group.fields.push(f.source_table || !model ? f : { ...f, source_table: model.name })
      continue
    }
    if (['OWNERID', 'MODIFIERID', 'CREATIONDATE', 'MODIFIEDDATE'].includes(f.original)) {
      let log = result.find((g) => g.key === 'logs')
      if (!log) {
        log = { key: 'logs', title: '日志', fields: [] }
        result.push(log)
      }
      log.fields.push(f)
    } else group.fields.push(f)
  }
  // A section holding only blank layout cells (e.g. a legacy "分隔") has nothing to show.
  return result.filter((g) => g.fields.some((f) => f.display_type !== 'blank'))
}
