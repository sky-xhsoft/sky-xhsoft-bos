import { ref, type Ref } from 'vue'
import { api } from '../../api'
import { metadataDraftMessage } from '../../api/metadataDraft'
import { Message } from '../../components/common/messages'
import type { PrintChoices, PrintTemplate } from '../print/PrintPanel.vue'
import type { MoreProps } from './useMoreActions'
import type { Artifact, Capabilities } from './types'

export function useMorePrint(
  props: MoreProps,
  dependencies: {
    caps: Ref<Capabilities | undefined>
    artifact: Ref<Artifact | undefined>
    run: (work: () => Promise<void>) => Promise<void>
    query: () => unknown
    acceptDraft: () => void
  },
) {
  const { caps, artifact, run, query, acceptDraft } = dependencies
  const templateID = ref<string>()
  const templates = ref<{ id: string; values: Record<string, unknown> }[]>([])
  const canGenerate = ref(false)
  const remember = ref(false)
  // One 套打 entry combines JRXML and table templates; choices remain mutually exclusive.
  const jrxmlTemplates = ref<PrintTemplate[]>([])
  const jrxmlTemplate = ref('')
  async function loadTemplates() {
    const [data, jrxml] = await Promise.all([
      // Table templates print through the export right (BulkExport).
      caps.value?.export
        ? api<{ rows: typeof templates.value; preferred: string; can_generate?: boolean }>(
            `/a/lists/${props.model.name}/templates`,
          )
        : { rows: [], preferred: '', can_generate: false },
      // Without RE_REPORT / RE_V_CXTAB rights the list holds only table templates.
      api<PrintChoices>(`/bc/print/${props.model.name}/templates`).catch(() => undefined),
    ])
    canGenerate.value = data.can_generate === true
    templates.value = data.rows
    jrxmlTemplates.value = (jrxml?.templates ?? []).filter((t) => !props.object || t.type === 'O')
    const tablePreferred = data.rows.some((row) => row.id === data.preferred)
    const jrxmlChoice = (reference?: string) =>
      jrxmlTemplates.value.some((t) => t.reference === reference) ? reference! : ''
    const gridDefault = data.rows.find((r) => r.values.is_default === true)?.id
    const configured = jrxmlTemplates.value.find((t) => t.is_default)?.reference
    // Own preference first (JRXML, then table template), then the JRXML system default.
    jrxmlTemplate.value =
      jrxmlChoice(jrxml?.preferred) ||
      (tablePreferred ? '' : configured || (gridDefault ? '' : jrxmlChoice(jrxml?.default)))
    templateID.value = jrxmlTemplate.value
      ? undefined
      : tablePreferred
        ? data.preferred
        : gridDefault || data.rows[0]?.id
  }
  async function autoTemplate() {
    await run(async () => {
      await api<{ id: string }>(`/a/lists/${props.model.name}/templates`, 'POST', {})
      await loadTemplates()
      jrxmlTemplate.value = ''
      templateID.value = undefined
      Message.success(metadataDraftMessage)
    })
  }
  async function printPreview() {
    await run(async () => {
      artifact.value = await api<Artifact>(`/a/lists/${props.model.name}/print`, 'POST', {
        query: query(),
        template_id: templateID.value,
        remember: remember.value,
      })
      acceptDraft()
    })
  }
  return {
    templateID,
    templates,
    remember,
    jrxmlTemplates,
    jrxmlTemplate,
    loadTemplates,
    autoTemplate,
    canGenerate,
    printPreview,
  }
}
