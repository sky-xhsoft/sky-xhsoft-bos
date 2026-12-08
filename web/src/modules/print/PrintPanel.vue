<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../../api'

// JRXML printing (RE_REPORT / RE_V_CXTAB): template choice, declared parameters,
// HTML preview and browser print. Used by the object toolbar 打印 (PrintButton, own
// template list) and by 更多 → 套打, which passes the chosen template in `template`.
export type PrintTemplate = {
  reference: string
  name: string
  type: 'O' | 'L'
  fileurl: string
  is_default?: boolean
  allow_fg: boolean
}
export type PrintChoices = {
  templates: PrintTemplate[]
  preferred: string
  default: string
  notice: string
}
export type PrintQuery = { filter: Record<string, unknown>; sort: string; direction: string }
type Parameter = { name: string; kind: 'string' | 'number' | 'boolean'; default: unknown }
type Preview = { html: string; template: string; rows: number; warnings: string[] }
const props = defineProps<{
  table: string
  ids: (string | number)[]
  mode: 'O' | 'L'
  query?: PrintQuery
  /** Chosen outside (套打); the panel then shows no template list of its own. */
  template?: string
  /** allow_fg of the outside template. */
  allowFg?: boolean
}>()
const emit = defineEmits<{ preference: [] }>()
const busy = ref(false)
const error = ref('')
const message = ref('')
const choices = ref<PrintChoices>()
const own = ref('')
const selected = computed(() => props.template ?? own.value)
const choicesPath = computed(
  () => `/bc/print/${props.table}/templates${props.mode === 'L' ? '?mode=L' : ''}`,
)
const hasRecords = computed(() => !!props.ids.length || !!props.query)
const preview = ref<Preview>()
const frame = ref<HTMLIFrameElement>()
const parameters = ref<Parameter[]>([])
const parameterValues = ref<Record<string, string | boolean>>({})
const parameterTouched = ref<Record<string, boolean>>({})
const parametersBusy = ref(false)
const foreground = computed(() =>
  props.template !== undefined
    ? props.allowFg
    : choices.value?.templates.find((t) => t.reference === own.value)?.allow_fg,
)
let parameterVersion = 0
let generation = 0
function invalidate() {
  generation++
  preview.value = undefined
  error.value = ''
  message.value = ''
  busy.value = false
}
watch(() => [props.table, props.ids.join(','), props.mode, props.query], invalidate)
async function loadParameters() {
  preview.value = undefined
  parameters.value = []
  parameterValues.value = {}
  parameterTouched.value = {}
  const version = ++parameterVersion
  if (props.template === undefined && !choices.value) return
  parametersBusy.value = true
  try {
    const result = await api<{ parameters: Parameter[] }>(
      `/bc/print/${props.table}/parameters?template=${encodeURIComponent(selected.value)}`,
    )
    if (version !== parameterVersion) return
    parameters.value = result.parameters
    for (const p of result.parameters)
      parameterValues.value[p.name] =
        p.kind === 'boolean' ? p.default === true : String(p.default ?? '')
  } catch (e) {
    if (version === parameterVersion) error.value = (e as Error).message
  } finally {
    if (version === parameterVersion) parametersBusy.value = false
  }
}
watch([selected, choices], loadParameters)
watch(
  parameterValues,
  () => {
    preview.value = undefined
  },
  { deep: true },
)
async function run(task: () => Promise<void>) {
  const version = generation
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    await task()
  } catch (e) {
    if (generation === version) error.value = (e as Error).message
  } finally {
    if (generation === version) busy.value = false
  }
}
async function loadChoices() {
  const version = generation
  await run(async () => {
    const result = await api<PrintChoices>(choicesPath.value)
    if (generation !== version) return
    choices.value = result
    own.value = result.default
  })
}
onMounted(() => {
  if (props.template === undefined) void loadChoices()
  else void loadParameters()
})
async function generate(direct = false) {
  const version = generation
  preview.value = undefined
  await run(async () => {
    const result = await api<Preview>(`/bc/print/${props.table}/preview`, 'POST', {
      ids: props.ids.map(String),
      mode: props.mode,
      template: selected.value,
      format: 'htm',
      parameters: Object.fromEntries(
        parameters.value
          .filter((p) => p.default !== null || parameterTouched.value[p.name])
          .map((p) => [p.name, parameterValues.value[p.name]]),
      ),
      direct,
      ...(props.query ? { query: props.query } : {}),
    })
    if (generation === version) preview.value = result
  })
}
async function preference(reset = false) {
  await run(async () => {
    await api(
      `/bc/print/${props.table}/preference`,
      reset ? 'DELETE' : 'PUT',
      reset ? undefined : { template: selected.value, format: 'htm' },
    )
    message.value = reset ? '已恢复系统缺省' : '已保存本人的打印偏好'
    if (reset && props.template === undefined) {
      choices.value = await api<PrintChoices>(choicesPath.value)
      own.value = choices.value.default
    }
    emit('preference')
  })
}
</script>
<template>
  <div class="bc-print-controls">
    <p>
      <template v-if="query">当前查询结果</template>
      <template v-else>{{ mode === 'O' ? '当前对象' : '选中记录' }}：{{ ids.length }} 条</template>
      · HTML 预览 / 浏览器打印
    </p>
    <a-alert v-if="choices">{{ choices.notice }}</a-alert>
    <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
    <a-alert v-if="message" type="success">{{ message }}</a-alert>
    <template v-if="template === undefined">
      <label for="bc-print-template">打印模板</label>
      <select id="bc-print-template" v-model="own" :disabled="busy">
        <option v-if="mode === 'O'" value="">系统自动选择</option>
        <option v-if="own && !choices?.templates.some((t) => t.reference === own)" :value="own">
          失效偏好：{{ own }}
        </option>
        <option
          v-for="item in choices?.templates.filter((t) => mode === 'L' || t.type === 'O')"
          :key="item.reference"
          :value="item.reference"
        >
          {{ item.name }} · {{ item.type === 'O' ? '单对象' : '列表'
          }}{{ item.fileurl ? '' : '（未上传文件）' }}
        </option>
      </select>
    </template>
    <div v-for="p in parameters" :key="p.name" class="bc-print-parameter">
      <label :for="`bc-param-${p.name}`">{{ p.name }}</label>
      <input
        v-if="p.kind === 'boolean'"
        :id="`bc-param-${p.name}`"
        v-model="parameterValues[p.name]"
        type="checkbox"
        :disabled="busy"
        @change="parameterTouched[p.name] = true"
      />
      <input
        v-else
        :id="`bc-param-${p.name}`"
        v-model="parameterValues[p.name]"
        :inputmode="p.kind === 'number' ? 'decimal' : 'text'"
        maxlength="4096"
        :disabled="busy"
        @change="parameterTouched[p.name] = true"
      />
    </div>
    <div class="bc-print-buttons">
      <a-button :loading="busy" :disabled="parametersBusy || !hasRecords" @click="generate()">
        生成预览
      </a-button>
      <a-button
        v-if="foreground"
        :disabled="busy || parametersBusy || !hasRecords"
        @click="generate(true)"
      >
        直接预览
      </a-button>
      <a-button :disabled="busy || !selected" @click="preference()">保存打印偏好</a-button>
      <a-button :disabled="busy" @click="preference(true)">恢复系统缺省</a-button>
      <a-button :disabled="busy || !preview" @click="frame?.contentWindow?.print()">
        打印预览结果
      </a-button>
    </div>
    <p v-if="preview">已生成 {{ preview.rows }} 条记录 · 模板 {{ preview.template }}</p>
    <iframe
      v-if="preview"
      ref="frame"
      title="JRXML 打印预览"
      :srcdoc="preview.html"
      sandbox="allow-same-origin allow-modals"
      class="bc-print-frame"
    />
  </div>
</template>
<style scoped>
.bc-print-controls {
  display: grid;
  gap: 12px;
}
.bc-print-buttons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.bc-print-controls select {
  max-width: 100%;
  padding: 8px;
}
.bc-print-frame {
  width: 100%;
  height: 55vh;
  border: 1px solid var(--color-border-2);
  background: white;
}
</style>
