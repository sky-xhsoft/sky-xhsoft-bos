import { recordLocks } from './recordLocks'
import { useLatestRequest } from './useLatestRequest'
import {
  listLegends,
  optionRowClasses,
  renderStyledOption,
  styleTones,
} from '../components/list/optionStyles'
import { computed, ref, type Ref as VueRef } from 'vue'
import { type ColDef, type ICellRendererParams } from 'ag-grid-community'
import {
  api,
  editable,
  listVisible,
  type Model,
  type Row,
  type Field,
  type Ref,
  type Layout,
} from '../api'
import { referenceParams, referenceText, referenceParents } from '../modules/catalog/references'
import type { ListProps, ListEmit, ListFieldEditing } from './listTypes'
import { childEditor } from './childEditor'
import SortHeader from '../components/list/SortHeader.vue'
import { renderFileLink } from '../components/common/fileUpload'
import { safeImageURL } from '../components/common/imageURL'
import { previewImage } from '../components/common/imagePreview'
import { richtextText, richtextSummary } from '../components/common/richtextDisplay'
import { xmlSummary } from '../components/common/xmlDisplay'
import { jsonText, structuredTextValue } from '../components/common/jsonDisplay'
import { dateTimeText, dateTimeWithOffset } from '../components/common/dateTime'
import { optionValues } from '../components/common/selectionControl'
import { formatNumber } from '../components/common/fieldDisplay'
import {
  referenceSelectionLabel,
  type ReferenceSelection,
} from '../components/common/referenceSelection'

function multipleField(f: Field) {
  return (
    !!f.multiple || ['checkbox-group', 'multiselect', 'popup-multi'].includes(f.display_type ?? '')
  )
}

// Grid renderers and per-target choice loading stay separate from query/paging state.
export function useListColumns(
  props: ListProps,
  emit: ListEmit,
  model: VueRef<Model | undefined>,
  layout: VueRef<Layout | undefined>,
  editing: VueRef<boolean>,
  changes: VueRef<Record<number, Record<string, unknown>>>,
  rememberOriginal?: (id: number, key: string, value: unknown) => void,
) {
  const picking = ref<ListFieldEditing>()
  const fieldEditing = ref<ListFieldEditing>()
  const inlineValues = ref<Record<string, (string | number)[]>>({})
  const inlineLabels = ref<Record<string, Record<string, string>>>({})
  // P3: choices feed the inline editors only, so they load in editing mode, for the shown
  // editable reference / option columns, once per field and model.
  const loadedChoices = new Set<string>()
  let loadedModel: Model | undefined
  const reads = useLatestRequest()
  let signal: AbortSignal | undefined
  async function loadInlineChoices() {
    if (!model.value) return
    if (loadedModel !== model.value) {
      signal = reads.start()
      loadedModel = model.value
      loadedChoices.clear()
    }
    if (props.readonly || !editing.value) return
    const owner = model.value
    const options = { signal }
    type Choice = { value: string | number; label: string }
    const requests = new Map<string, Promise<Choice[]>>()
    const shown = new Set((layout.value?.selections ?? []).map((s) => s.key))
    await Promise.all(
      model.value.fields.map(async (f) => {
        const key = f.reference ? 'ref:' + f.id : f.option_group ? 'group:' + f.option_group : ''
        if (!key || !shown.has(f.key) || loadedChoices.has(f.key) || multipleField(f)) return
        if (!listVisible(f, !!props.parent)) return
        if (!editable(f, false) && !editable(f, true)) return
        if (props.parent && f.reference_name === props.parent.table) return
        loadedChoices.add(f.key)
        if (!requests.has(key)) {
          requests.set(
            key,
            f.reference
              ? api<Ref[]>(
                  `/references/${f.reference}?limit=10000${referenceParams(f)}`,
                  'GET',
                  undefined,
                  options,
                ).then((rows) => rows.map((r) => ({ value: r.id, label: referenceText(r) })))
              : api<{ rows: Row[] }>(
                  `/data/sys_limitvalue?filter=${encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: f.option_group, isactive: 'Y' }))}&page_size=100`,
                  'GET',
                  undefined,
                  options,
                ).then((data) =>
                  data.rows.map((r) => ({ value: String(r.value), label: String(r.description) })),
                ),
          )
        }
        try {
          const choices = await requests.get(key)!
          if (options.signal?.aborted || model.value !== owner) return
          inlineValues.value[f.key] = choices.map((c) => c.value)
          inlineLabels.value[f.key] = Object.fromEntries(
            choices.map((c) => [String(c.value), c.label]),
          )
        } catch (e) {
          if (options.signal?.aborted || model.value !== owner) return
          loadedChoices.delete(f.key)
          throw e
        }
      }),
    )
  }
  function updateCell(f: Field, p: ICellRendererParams, input: HTMLElement, value: unknown) {
    rememberOriginal?.(p.data.id, f.key, p.data[f.key])
    p.data[f.key] = value
    delete p.data[f.key + '_label']
    p.data._saveError = false
    const cell = input.closest('.ag-cell')
    cell?.classList.add('cell-modified')
    cell?.classList.remove('cell-invalid')
    // Update draft colors without recreating the active input or losing focus.
    if (f.option_group) {
      const row = input.closest('.ag-row')
      const classes = optionRowClasses(
        listLegends(model.value, layout.value, !!props.parent, editing.value),
        p.data,
      )
      for (const tone of styleTones)
        row?.classList.toggle('list-row-' + tone, classes.includes('list-row-' + tone))
    }
    for (const child of model.value?.fields ?? []) {
      if (referenceParents(child).includes(f.key)) {
        p.data[child.key] = null
        changes.value[p.data.id] = { ...(changes.value[p.data.id] ?? {}), [child.key]: null }
        p.api.refreshCells({ rowNodes: [p.node], columns: [child.key], force: true })
      }
    }
    changes.value[p.data.id] = { ...(changes.value[p.data.id] ?? {}), [f.key]: value }
  }
  function renderCell(f: Field, p: ICellRendererParams) {
    const formattedText = structuredTextValue(f, p.value)
    const textJSON = formattedText !== undefined
    const structuredControl = ['json-form', 'scope-condition'].includes(f.display_type ?? '')
    // PROPS ispassword / password obtain manner: never show the value in the list.
    if ((f.password || f.obtain === 'password') && p.value != null && p.value !== '')
      return '******'
    if (
      !props.readonly &&
      editing.value &&
      (p.data.id < 0 ? model.value?.mask.includes('A') : model.value?.mask.includes('M')) &&
      p.data?._writable !== false &&
      !recordLocks(p.data)['field.' + f.key] &&
      editable(f, p.data.id < 0) &&
      !(props.parent && f.reference_name === props.parent.table)
    ) {
      if (
        structuredControl ||
        multipleField(f) ||
        ['image', 'file', 'richtext', 'xml'].includes(f.display_type ?? '')
      ) {
        const wrapper = document.createElement('div')
        wrapper.className = 'inline-reference'
        const button = document.createElement('button')
        button.type = 'button'
        button.className = 'inline-cell-input'
        button.setAttribute('aria-label', `编辑${f.label} ${p.data.id}`)
        button.textContent = structuredControl
          ? jsonText(p.value, false) || '编辑…'
          : f.reference
            ? referenceSelectionLabel(p.value as ReferenceSelection) || '选择…'
            : ['image', 'richtext', 'xml'].includes(f.display_type ?? '')
              ? p.value
                ? `编辑${f.display_type === 'image' ? '图片' : f.display_type === 'xml' ? 'XML' : '富文本'}…`
                : '上传图片…'
              : f.display_type === 'file'
                ? p.value
                  ? '编辑附件…'
                  : '上传附件…'
                : String(p.data?.[f.key + '_label'] ?? optionValues(p.value).join('、')) || '选择…'
        button.title = button.textContent
        button.addEventListener('click', () => {
          const target = f.reference ? picking : fieldEditing
          target.value = {
            field: { ...f, multiple: multipleField(f) },
            record: p.data,
            confirm: (value) => {
              updateCell(f, p, button, value)
              target.value = undefined
              p.api.refreshCells({ rowNodes: [p.node], columns: [f.key], force: true })
            },
          }
        })
        button.addEventListener('keydown', (e) => e.stopPropagation())
        wrapper.addEventListener('dblclick', (e) => e.stopPropagation())
        wrapper.append(button)
        if (f.reference) {
          const clear = document.createElement('button')
          clear.type = 'button'
          clear.textContent = '×'
          clear.setAttribute('aria-label', '清除' + f.label)
          clear.addEventListener('click', () => {
            updateCell(f, p, button, {
              ids: [],
              _revision: (p.value as ReferenceSelection)?._revision,
            })
            p.api.refreshCells({ rowNodes: [p.node], columns: [f.key], force: true })
          })
          wrapper.append(clear)
        }
        return wrapper
      }
      const boolean = f.option_group === 238
      const input =
        f.reference || (f.option_group && !boolean)
          ? document.createElement('select')
          : document.createElement(
              textJSON || ['COMMENTS', 'PROPS', 'FILTER', 'REGEXPRESSION'].includes(f.original)
                ? 'textarea'
                : 'input',
            )
      input.className = 'inline-cell-input'
      input.setAttribute('aria-label', `编辑${f.label} ${p.data.id}`)
      if (input instanceof HTMLSelectElement) {
        const blank = document.createElement('option')
        blank.value = ''
        blank.textContent = '—'
        input.append(blank)
        for (const value of inlineValues.value[f.key] ?? []) {
          const option = document.createElement('option')
          option.value = String(value)
          option.textContent = inlineLabels.value[f.key]?.[String(value)] ?? String(value)
          input.append(option)
        }
      } else if (input instanceof HTMLInputElement) {
        input.type = boolean
          ? 'checkbox'
          : f.type === 'number'
            ? 'number'
            : f.type === 'date'
              ? f.datetime
                ? 'datetime-local'
                : 'date'
              : 'text'
        if (boolean) input.checked = p.value === 'Y'
        if (input.type === 'number') input.step = 'any'
        if (input.type === 'datetime-local') input.step = '1'
      }
      if (!(input instanceof HTMLSelectElement) && f.max_length) input.maxLength = f.max_length
      input.value =
        p.value == null
          ? ''
          : f.type === 'date'
            ? f.datetime
              ? dateTimeText(p.value, 'T')
              : String(p.value).slice(0, 10)
            : (formattedText ?? String(p.value))
      if (
        input instanceof HTMLSelectElement &&
        p.value != null &&
        !Array.from(input.options).some((o) => o.value === String(p.value))
      )
        input.add(new Option(String(p.data?.[f.key + '_label'] ?? p.value), String(p.value)))
      if (f.reference && f.reference_parent && input instanceof HTMLSelectElement) {
        api<Ref[]>(`/references/${f.reference}?limit=10000${referenceParams(f, p.data)}`)
          .then((rows) => {
            input.replaceChildren(new Option('—', ''))
            for (const row of rows) input.add(new Option(referenceText(row), String(row.id)))
            input.value = p.value == null ? '' : String(p.value)
          })
          .catch((error: Error) => {
            input.disabled = true
            input.title = error.message
          })
      }

      const update = (value: unknown) => updateCell(f, p, input, value)
      const inputValue = () =>
        boolean && input instanceof HTMLInputElement
          ? input.checked
            ? 'Y'
            : 'N'
          : input.value === ''
            ? null
            : f.type === 'number'
              ? Number(input.value)
              : f.type === 'date' && f.datetime
                ? dateTimeWithOffset(input.value)
                : input.value
      input.addEventListener('input', () => update(inputValue()))
      input.addEventListener('change', () => p.node.setDataValue(f.key, inputValue()))
      input.addEventListener('keydown', (e) => {
        e.stopPropagation()
        if ((e as KeyboardEvent).key === 'Enter' && !(input instanceof HTMLTextAreaElement))
          input.blur()
      })
      input.addEventListener('dblclick', (e) => e.stopPropagation())
      if (f.reference) {
        const wrapper = document.createElement('div')
        wrapper.className = 'inline-reference'
        wrapper.append(input)
        const picker = document.createElement('button')
        picker.type = 'button'
        picker.textContent = '⌕'
        picker.setAttribute('aria-label', '选择' + f.label)
        picker.addEventListener('click', () => {
          picking.value = {
            field: f,
            record: p.data,
            confirm: (value) => {
              update(value)
              picking.value = undefined
              p.api.refreshCells({ rowNodes: [p.node], columns: [f.key], force: true })
            },
          }
        })
        wrapper.append(picker)
        if (f.reference && multipleField(f))
          return referenceSelectionLabel(p.value as ReferenceSelection) || '—'
        if (f.reference_name && p.value) {
          const jump = document.createElement('button')
          jump.type = 'button'
          jump.textContent = '↗'
          jump.setAttribute('aria-label', '跳转' + f.label)
          jump.addEventListener('click', () =>
            emit('jump', f.reference_name!, Number(p.data[f.key])),
          )
          wrapper.append(jump)
        }
        return wrapper
      }
      return input
    }
    const styled = renderStyledOption(
      f,
      model.value,
      p.value,
      String(p.valueFormatted ?? p.data?.[f.key + '_label'] ?? p.value ?? '—'),
    )
    if (styled) return styled
    if (f.display_type === 'file') return renderFileLink(p.value)
    // DisplaySetting image: a thumbnail; click shows the full image in a centered dialog.
    const image = f.display_type === 'image' ? safeImageURL(String(p.value ?? '')) : ''
    if (image) {
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'image-thumb image-cell-thumb'
      button.setAttribute('aria-label', `查看大图 ${f.label} ${p.data?.id ?? ''}`.trim())
      const img = document.createElement('img')
      img.src = image
      img.alt = f.label
      button.append(img)
      button.addEventListener('click', () => previewImage(image, f.label))
      return button
    }
    if (f.reference && multipleField(f))
      return referenceSelectionLabel(p.value as ReferenceSelection) || '—'
    if (f.reference_name && p.value) {
      const button = document.createElement('button')
      button.className = 'row-open reference-jump'
      button.textContent = '↗ ' + String(p.data?.[f.key + '_label'] ?? p.value)
      button.setAttribute('aria-label', '跳转' + f.label + ' ' + p.value)
      button.addEventListener('click', () => emit('jump', f.reference_name!, Number(p.value)))
      return button
    }
    if (
      textJSON ||
      structuredControl ||
      ['json', 'xml', 'richtext'].includes(f.display_type ?? '')
    ) {
      const cell = document.createElement('span')
      cell.textContent =
        (textJSON
          ? formattedText
          : f.display_type === 'richtext'
            ? richtextSummary(p.value)
            : f.display_type === 'xml'
              ? xmlSummary(p.value)
              : jsonText(p.value, false)) || '—'
      cell.title = textJSON
        ? formattedText
        : f.display_type === 'richtext'
          ? richtextText(p.value)
          : f.display_type === 'xml'
            ? String(p.value ?? '')
            : jsonText(p.value, true)
      Object.assign(cell.style, {
        display: 'block',
        overflow: 'hidden',
        textOverflow: 'ellipsis',
        whiteSpace: textJSON ? 'pre-wrap' : 'nowrap',
        fontFamily: 'monospace',
      })
      return cell
    }
    return p.valueFormatted ?? (p.value == null ? '—' : String(p.value))
  }

  const columns = computed<ColDef[]>(() => {
    const policy = childEditor(props.relation)
    const cols: ColDef[] = [
      {
        headerName: '操作',
        colId: 'open',
        pinned: 'left',
        width: 88,
        sortable: false,
        hide: !!props.relation && !policy.panel && !policy.popup,
        cellRenderer: (p: { data: Row }) => {
          if (p.data.id < 0) return ''
          const b = document.createElement('button')
          b.className = 'row-open'
          const panel = !!props.relation && policy.panel
          b.textContent = panel ? '编辑行' : '打开'
          b.setAttribute('aria-label', `${panel ? '编辑行' : '打开记录'} ${p.data.id}`)
          b.addEventListener('click', () => emit('open', p.data.id))
          return b
        },
      },
    ]
    for (const s of layout.value?.selections ?? []) {
      const f = model.value?.fields.find((f) => f.key === s.key)
      if (!f || !listVisible(f, !!props.parent)) continue
      cols.push({
        headerName: s.d,
        field: s.key,
        colId: s.key,
        // Referenced table PROPS embed_obj_hide: hidden while editing in the list.
        hide: editing.value && !!f.embed_hide,
        minWidth: f.statsize ? 80 : 140,
        // STATSIZE (平均长度): the column's characters in list editing / printing.
        width: f.statsize
          ? Math.max(88, Math.min(600, f.statsize * 9 + 28))
          : s.d.length > 6
            ? 200
            : 165,
        sortable: true,
        headerComponent: SortHeader,
        comparator: () => 0,
        editable: false,
        cellEditor:
          f.reference || f.option_group
            ? 'agSelectCellEditor'
            : f.type === 'number'
              ? 'agNumberCellEditor'
              : 'agTextCellEditor',
        cellEditorParams: { maxLength: f.max_length, values: inlineValues.value[f.key] ?? [] },
        valueParser: (p) =>
          f.type === 'number' ? (p.newValue === '' ? null : Number(p.newValue)) : p.newValue,
        cellClassRules: {
          'cell-readonly': (p) =>
            !!props.readonly ||
            p.data?._writable === false ||
            !!recordLocks(p.data)['field.' + f.key] ||
            !editable(f, p.data?.id < 0) ||
            (p.data?.id < 0
              ? !model.value?.mask.includes('A')
              : !model.value?.mask.includes('M')) ||
            !!(props.parent && f.reference_name === props.parent.table),
          'cell-numeric': () => f.type === 'number' && !f.reference && !f.option_group,
          'cell-modified': (p) => !!changes.value[p.data?.id] && f.key in changes.value[p.data.id]!,
          'cell-invalid': (p) =>
            !!p.data?._saveError &&
            !!changes.value[p.data.id] &&
            f.key in changes.value[p.data.id]!,
        },
        cellRenderer: (p: ICellRendererParams) => renderCell(f, p),
        valueFormatter: (p) => {
          const label = p.data?.[s.key + '_label']
          if (label) return String(label)
          const value = p.value
          if (value == null) return '—'
          if (f.datetime) return dateTimeText(value)
          if (f.type === 'date') return String(value).replace('T', ' ').slice(0, 19)
          if (f.type === 'number' && !f.option_group)
            return formatNumber(value, f.display_props?.format) ?? String(value)
          if (
            ['text', 'textarea', 'json-form', 'scope-condition'].includes(f.display_type ?? '') &&
            typeof value === 'object'
          )
            return jsonText(value)
          return String(value)
        },
      })
    }
    return cols
  })

  return { columns, loadInlineChoices, picking, fieldEditing }
}
