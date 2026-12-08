<script setup lang="ts">
import { useLatestRequest } from '../../composables/useLatestRequest'
import { randomKey } from '../../api/randomKey'
import { computed, defineAsyncComponent, ref, watch, onMounted, onUnmounted, useId } from 'vue'
import ConfigIcon from '../../components/common/ConfigIcon.vue'
import { useCloseGuard } from '../../components/common/closeScope'
import { api } from '../../api'
import { prepareAction } from './actionFlow'
import type { RelatedTarget } from './relatedTarget'
import { runScriptSteps } from './scriptSteps'
import { checkUIEffect, runUIScript } from './uiScript'
import { tableActions } from './actionCache'
import { Modal } from '@arco-design/web-vue'
import { Message } from '../../components/common/messages'
const RegisteredActionEffect = defineAsyncComponent(() => import('./RegisteredActionEffect.vue'))
const ProcessLauncher = defineAsyncComponent(() => import('./ProcessLauncher.vue'))
const ActionObjectParameter = defineAsyncComponent(() => import('./ActionObjectParameter.vue'))
interface Action {
  id: number
  label: string
  icon?: string
  placement: string
  save: string
  comments: string
  target: string
  enabled: boolean
  type?: string
  multi_select?: boolean
  draft_preview?: boolean
  read_only?: boolean
  reason: string
  parameters: { key: string; label: string; required: boolean; table?: string }[]
}
interface Effect {
  script?: string
  ui_effects?: string[]
  code: number
  message: string
  target?: string
  ui?: string
}
const formID = useId()
const props = defineProps<{
  table: string
  draft?: Record<string, unknown>
  boundAction?: number
  boundLabel?: string
  placements: string[]
  rows?: Record<string, unknown>[]
  ids?: number[]
  readonly?: boolean
  dirty?: boolean
  save?: () => Promise<boolean | undefined>
  /** Open record of an object toolbar: FILTER decides per record (ObjButtonAction.canDisplay). */
  record?: number
  /** Menu items (listmenuitem / objmenuitem) go into the host's 更多 menu, not 更多动作. */
  menuInMore?: boolean
}>()
const emit = defineEmits<{
  refresh: []
  close: []
  open: [table: string, id: number]
  /** 11: a related record or filtered list the host page opens (url new: / list:). */
  related: [target: RelatedTarget]
  /** Menu items handed to the host's 更多 (menuInMore). */
  menu: [items: { id: number; label: string; icon?: string; enabled: boolean; reason: string }[]]
}>()
const actions = ref<Action[]>([])
const error = ref('')
const busy = ref(false)
const preparing = ref(false)
const opening = ref(false)
const ui = ref<{ key: string; args: Record<string, string>; id: number; instance: number }>()
let activeScript: AbortController | undefined
const blocked = computed(() => busy.value || preparing.value || opening.value)
const selected = ref<Action>()
/** SYS_PROCESS id whose instance dialog an adproc action opened. */
const launching = ref<number>()
const parameters = ref<Record<string, string>>({})
const saveChoice = ref(false)
const guardClose = useCloseGuard(
  () => !!selected.value && Object.values(parameters.value).some((value) => !!value),
  () => busy.value,
)
function closeParameters() {
  guardClose(() => {
    selected.value = undefined
  })
}
let mounted = true
let resolveSave: ((choice: string) => void) | undefined
const visible = computed(() =>
  actions.value.filter((a) =>
    props.boundAction
      ? a.id === props.boundAction
      : props.placements.includes(a.placement) &&
        !(props.draft && !props.record && a.type === 'ui' && !a.draft_preview),
  ),
)
const buttons = computed(() =>
  visible.value.filter((a) => props.boundAction || !a.placement.endsWith('menuitem')),
)
const menu = computed(() =>
  visible.value.filter((a) => !props.boundAction && a.placement.endsWith('menuitem')),
)
const reads = useLatestRequest()
async function loadActions() {
  const signal = reads.start()
  const table = props.table
  const record = props.record
  if (!table) return
  try {
    // Full record parameters preserve the server-side action FILTER.
    const result = record
      ? await api<Action[]>(`/b/actions/${table}?id=${record}`, 'GET', undefined, { signal })
      : await tableActions<Action>(table, signal)
    if (!signal.aborted && props.table === table && props.record === record) actions.value = result
  } catch {
    if (!signal.aborted) actions.value = []
  }
}
watch(
  () => [props.table, props.record],
  () => {
    activeScript?.abort()
    ui.value = undefined
    opening.value = false
    selected.value = undefined
    actions.value = []
    void loadActions()
  },
  { immediate: true },
)
watch(
  () => JSON.stringify(props.ids),
  () => {
    activeScript?.abort()
    selected.value = undefined
    ui.value = undefined
    opening.value = false
    if (saveChoice.value) choose('cancel')
  },
)
onMounted(() => window.addEventListener('xhsky-policy-changed', loadActions))
onUnmounted(() => {
  mounted = false
  activeScript?.abort()
  resolveSave?.('cancel')
  window.removeEventListener('xhsky-policy-changed', loadActions)
})
let pending: { fingerprint: string; key: string } | undefined
function choose(value: string) {
  saveChoice.value = false
  resolveSave?.(value)
  resolveSave = undefined
}
function unavailable(action: Action) {
  return (
    !action.enabled ||
    blocked.value ||
    (props.readonly && !action.read_only) ||
    (action.multi_select
      ? !props.ids?.length
      : (action.type === 'ui' || action.placement === 'fieldbutton') &&
        props.ids?.length !== 1 &&
        !(props.draft && action.draft_preview && !props.ids?.length))
  )
}
async function start(action: Action) {
  if (unavailable(action)) return
  preparing.value = true
  try {
    await prepareAndRun(action)
  } finally {
    preparing.value = false
  }
}
async function prepareAndRun(action: Action) {
  const table = props.table
  const ids = JSON.stringify(props.ids)
  error.value = ''
  const ready = await prepareAction(action, {
    dirty: props.dirty ?? false,
    save: () => (props.save ? props.save() : Promise.resolve(false)),
    askSave: () =>
      new Promise<string>((resolve) => {
        resolveSave = resolve
        saveChoice.value = true
      }),
    confirm: () =>
      new Promise<boolean>((resolve) =>
        Modal.confirm({
          title: action.label,
          content: action.comments,
          onOk: () => resolve(true),
          onCancel: () => resolve(false),
        }),
      ),
  })
  if (
    !ready ||
    !mounted ||
    table !== props.table ||
    ids !== JSON.stringify(props.ids) ||
    (props.boundAction && props.boundAction !== action.id) ||
    (props.readonly && !action.read_only)
  )
    return
  parameters.value = {}
  if (action.parameters.length) selected.value = action
  else await run(action)
}
async function run(action: Action) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  // The host's close handler refuses while this bar is busy (close guard), so a close
  // requested by the action (code 99 / script close) is emitted once busy is released.
  let closeHost = false
  try {
    const sourceTable = props.table
    const sourceIDs = JSON.stringify(props.ids)
    const fingerprint = JSON.stringify([props.table, action.id, props.ids, parameters.value])
    if (pending?.fingerprint !== fingerprint) pending = { fingerprint, key: randomKey() }
    const effect = await api<Effect>(`/b/actions/${props.table}/${action.id}/execute`, 'POST', {
      ids: props.ids ?? [],
      request_key: pending.key,
      confirmed: true,
      parameters: parameters.value,
    })
    pending = undefined
    selected.value = undefined
    if (!mounted || sourceTable !== props.table || sourceIDs !== JSON.stringify(props.ids)) return
    // Execute the script authorized by this request, even if the action list is older.
    if (effect.code === 10 && action.type === 'ui') {
      const ids = props.ids ?? []
      const target = Number(effect.target || 0)
      if (!effect.script || (ids.length === 1 ? target !== ids[0] : !!target)) {
        throw new Error('界面动作执行回执无效')
      }
      const record = props.draft ?? (ids.length === 1 ? props.rows?.[0] : undefined)
      const controller = new AbortController()
      activeScript = controller
      const confirmations = new Set<ReturnType<typeof Modal.confirm>>()
      try {
        await runUIScript(
          effect.script,
          {
            table: sourceTable,
            id: target || undefined,
            ids,
            rows: props.rows ?? (target && record ? [record] : []),
            record,
          },
          {
            effect: (key, args) => {
              checkUIEffect(key, effect.ui_effects ?? [])
              opening.value = true
              ui.value = { key, args, id: target, instance: (ui.value?.instance ?? 0) + 1 }
            },
            openObject: (table, id) => emit('open', table, id),
            openList: (table, filter) => emit('related', { table, filter }),
            confirm: (text) =>
              new Promise<boolean>((resolve) => {
                const modal = Modal.confirm({
                  title: action.label,
                  content: text,
                  onOk: () => resolve(true),
                  onCancel: () => resolve(false),
                  onClose: () => {
                    confirmations.delete(modal)
                    resolve(false)
                  },
                })
                confirmations.add(modal)
              }),
            message: (text) => Message.info(text),
            refresh: () => {
              emit('refresh')
              if (props.record) void loadActions()
            },
            close: () => {
              closeHost = true
            },
          },
          { signal: controller.signal },
        )
      } finally {
        if (controller.signal.aborted) closeHost = false
        for (const modal of confirmations) modal.close()
        activeScript = undefined
      }
    }
    if (effect.message) Message.success(effect.message)
    if (effect.code === 1) {
      emit('refresh')
      if (props.record) void loadActions()
    }
    if (effect.code === 2) {
      window.dispatchEvent(new Event('xhsky-policy-changed'))
      emit('refresh')
    }
    if (effect.code === 3 && effect.target)
      window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: effect.target }))
    if (effect.code === 4 && effect.ui === 'notice')
      Modal.info({ title: action.label, content: effect.message })
    // Configured SYS_ACTION (R1): 5 opens the URL (ObjButtonAction / ListButtonAction
    // popup_window), 6 opens the process's 创建任务实例 dialog (adproc, addpi.jsp).
    if (effect.code === 5 && effect.target)
      window.open(effect.target, effect.ui || '_blank', 'noopener')
    if (effect.code === 6 && effect.target) launching.value = Number(effect.target)
    // Ported legacy scripts: 7 opens "<table>/<id>" (触发对象), 8 downloads a same-site file.
    if (effect.code === 7 && effect.target) {
      const [table, id] = effect.target.split('/')
      if (table && Number(id) > 0) emit('open', table, Number(id))
    }
    if (effect.code === 8 && effect.target?.startsWith('/api/'))
      window.open(effect.target, '_blank', 'noopener')
    // 9: the action's script as page steps (js scripts, sp code 4).
    if (effect.code === 9 && effect.target)
      runScriptSteps(effect.target, {
        title: action.label,
        refresh: () => emit('refresh'),
        close: () => void (closeHost = true),
      })
    if (effect.code === 11 && effect.target)
      emit('related', JSON.parse(effect.target) as RelatedTarget)
    // 12: the page target of a url action; the shell opens it by its page key (X2a).
    if (effect.code === 12 && effect.target)
      window.dispatchEvent(new CustomEvent('xhsky-navigate', { detail: JSON.parse(effect.target) }))
    if (effect.code === 99) closeHost = true
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
    if (closeHost) emit('close')
  }
}
/** For the host's 更多 menu (menuInMore). */
function startByID(id: number) {
  const action = menu.value.find((a) => a.id === id)
  if (action) void start(action)
}
// Hand the items over by event, only when their content changes: hosts pass placements as
// inline arrays, so the computed menu is a new array on every host render (render loop).
const menuItems = computed(() =>
  JSON.stringify(
    menu.value.map((a) => ({
      id: a.id,
      label: a.label,
      icon: a.icon,
      enabled: !unavailable(a),
      reason: a.reason,
    })),
  ),
)
watch(menuItems, (items) => emit('menu', JSON.parse(items)), { immediate: true })
defineExpose({ startByID })
</script>
<template>
  <div
    v-if="
      buttons.length || (menu.length && !menuInMore) || selected || saveChoice || launching || error
    "
    class="b-action-bar"
    :aria-label="placements.join(' ') + ' 动作'"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <a-button
      v-for="action in buttons"
      :key="action.id"
      :disabled="unavailable(action)"
      :title="action.reason"
      @click="start(action)"
    >
      <template v-if="action.icon" #icon>
        <ConfigIcon class="action-icon" :src="action.icon" />
      </template>
      <span>{{ boundLabel || action.label }}</span>
    </a-button>
    <a-dropdown v-if="menu.length && !menuInMore" trigger="click">
      <a-button>更多动作</a-button>
      <template #content>
        <a-doption
          v-for="action in menu"
          :key="action.id"
          :disabled="unavailable(action)"
          @click="start(action)"
        >
          <template v-if="action.icon" #icon>
            <ConfigIcon class="action-icon" :src="action.icon" />
          </template>
          <span>{{ action.label }}</span>
        </a-doption>
      </template>
    </a-dropdown>
    <a-modal
      :visible="saveChoice"
      title="保存当前修改？"
      width="var(--density-dialog-small)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      @cancel="choose('cancel')"
    >
      <p>选择是否先保存当前对象的修改，再执行动作。</p>
      <template #footer>
        <div class="dialog-actions">
          <div class="dialog-secondary">
            <a-button @click="choose('discard')">直接执行</a-button>
          </div>
          <a-button @click="choose('cancel')">取消</a-button>
          <a-button type="primary" @click="choose('save')">保存并执行</a-button>
        </div>
      </template>
    </a-modal>
    <a-modal
      width="var(--density-dialog-small)"
      :visible="!!selected"
      :title="selected?.label"
      modal-class="b-action-parameters"
      @cancel="closeParameters"
    >
      <a-form
        :id="formID"
        :model="parameters"
        :disabled="busy"
        layout="vertical"
        @submit-success="selected && run(selected)"
      >
        <a-alert v-if="error" type="error">{{ error }}</a-alert>
        <a-form-item
          v-for="parameter in selected?.parameters"
          :key="parameter.key"
          :label="parameter.label"
          :required="parameter.required"
        >
          <ActionObjectParameter
            v-if="parameter.table"
            :table="parameter.table"
            :label="parameter.label"
            @select="parameters[parameter.key] = $event"
            @error="error = $event"
          />
          <a-input v-else v-model="parameters[parameter.key]" />
        </a-form-item>
      </a-form>
      <template #footer>
        <div class="dialog-actions">
          <a-button :disabled="busy" @click="closeParameters">取消</a-button>
          <a-button type="primary" html-type="submit" :form="formID" :loading="busy">执行</a-button>
        </div>
      </template>
    </a-modal>
  </div>
  <RegisteredActionEffect
    v-if="ui"
    :id="ui.id"
    :key="ui.instance"
    :table="table"
    :effect="ui.key"
    :args="ui.args"
    :draft="draft"
    @ready="opening = false"
    @refresh="
      () => {
        emit('refresh')
        loadActions()
      }
    "
    @open="(table, id) => emit('open', table, id)"
  />
  <ProcessLauncher v-if="launching" :process-id="launching" @close="launching = undefined" />
</template>
<style scoped>
.action-icon {
  margin-right: var(--density-small);
}
.b-action-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 8px 0;
}
.b-action-bar > .arco-alert {
  width: 100%;
}
.b-action-bar > .arco-btn {
  max-width: 100%;
  height: auto;
  min-height: 32px;
  white-space: normal;
  overflow-wrap: anywhere;
}
</style>
