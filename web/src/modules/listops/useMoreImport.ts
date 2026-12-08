import { computed, ref, type Ref } from 'vue'
import { api } from '../../api'
import type { MoreProps } from './useMoreActions'
import type { Plan, Outcome } from './types'

export function useMoreImport(
  props: MoreProps,
  dependencies: {
    strategy: Ref<string>
    separator: Ref<string>
    skipInvalid: Ref<boolean>
    plan: Ref<Plan | undefined>
    rows: Ref<Record<string, unknown>[]>
    outcome: Ref<Outcome | undefined>
    attempt: Ref<{ fingerprint: string; key: string } | undefined>
    error: Ref<string>
    run: (work: () => Promise<void>) => Promise<void>
  },
) {
  const { strategy, separator, skipInvalid, plan, rows, outcome, attempt, error, run } =
    dependencies
  const mode = ref('create')
  const file = ref<File>()
  const sheet = ref('')
  const validatedPlan = ref<Plan>()
  const importHistory = ref<{ id: string; outcome: Outcome }>()
  let validationRevision = 0
  const uniqueKey = ref('id')
  const ignoreEmpty = ref(false)
  const startRow = ref(2)
  const startColumn = ref(1)
  const skipRows = ref(0)

  function isCurrentImportPlan(candidate?: Plan) {
    return (
      !!file.value && !!candidate && candidate === validatedPlan.value && candidate === plan.value
    )
  }
  const canImport = computed(() => {
    const current = plan.value
    return (
      !!current &&
      isCurrentImportPlan(current) &&
      (current.rows.every((row) => !row.error) ||
        (strategy.value === 'per-row' && skipInvalid.value))
    )
  })

  function invalidateValidation() {
    validationRevision++
    validatedPlan.value = undefined
    plan.value = undefined
    rows.value = []
    outcome.value = undefined
    attempt.value = undefined
    skipInvalid.value = false
    error.value = ''
  }
  function resetImport() {
    file.value = undefined
    sheet.value = ''
    invalidateValidation()
  }
  async function templateFile() {
    await run(async () => {
      const response = await fetch(
        `/api/a/lists/${props.model.name}/import-template?mode=${mode.value}&format=xls`,
      )
      if (!response.ok) throw new Error((await response.json()).error)
      const url = URL.createObjectURL(await response.blob())
      const a = document.createElement('a')
      a.href = url
      a.download =
        props.model.name.toUpperCase() + (mode.value === 'create' ? '' : '-update') + '.xls'
      a.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    })
  }
  async function upload(inspect = false) {
    const selectedFile = file.value
    if (!selectedFile) {
      error.value = '请选择导入文件'
      return
    }
    if (!inspect) invalidateValidation()
    const revision = validationRevision
    const currentSeparator = separator.value
    const isStale = () =>
      file.value !== selectedFile ||
      (inspect ? separator.value !== currentSeparator : revision !== validationRevision)
    await run(async () => {
      const form = new FormData()
      form.append('file', selectedFile)
      form.append('separator', currentSeparator)
      form.append(
        'options',
        JSON.stringify({
          mode: inspect ? 'inspect' : mode.value,
          strategy: strategy.value,
          unique_key: uniqueKey.value.split(',').filter(Boolean),
          start_row: startRow.value,
          start_column: startColumn.value,
          skip_rows: skipRows.value,
          ignore_empty: ignoreEmpty.value,
          parent: props.context?.parent,
        }),
      )
      const data = await api<{ sheet: string; plan: Plan }>(
        `/a/lists/${props.model.name}/imports`,
        'POST',
        form,
      ).catch((e: unknown) => {
        if (!isStale()) throw e
      })
      if (!data || isStale()) return
      sheet.value = data.sheet
      if (!inspect) {
        validatedPlan.value = data.plan
        plan.value = data.plan
        rows.value = data.plan.rows.map((row: Plan['rows'][number]) => ({ ...row.draft }))
      }
    })
  }
  async function chooseFile(nextFile: File) {
    file.value = nextFile
    sheet.value = ''
    invalidateValidation()
    await upload(true)
  }
  return {
    mode,
    file,
    sheet,
    canImport,
    importHistory,
    isCurrentImportPlan,
    uniqueKey,
    ignoreEmpty,
    startRow,
    startColumn,
    skipRows,
    templateFile,
    upload,
    chooseFile,
    invalidateValidation,
    resetImport,
  }
}
