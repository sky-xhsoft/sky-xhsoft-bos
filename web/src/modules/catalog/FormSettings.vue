<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useExtensionContext } from '../../views/extensionContext'
import FormSourceSettings from './FormSourceSettings.vue'
import FormPageBindings from './FormPageBindings.vue'
import FormPrintBindings from './FormPrintBindings.vue'
import FormCapabilities from './FormCapabilities.vue'
import ReferenceLabelSettings from './ReferenceLabelSettings.vue'
import DuplicateRules from './DuplicateRules.vue'
import TimeRules from './TimeRules.vue'
import StateSettings from './StateSettings.vue'
import FieldCalculations from './FieldCalculations.vue'
import LayoutExtension from './LayoutExtension.vue'
import ValidationRules from './ValidationRules.vue'
import './configPanels.css'

const props = defineProps<{ table: string; id: number }>()
const {
  editor: { model, form },
  requestedObjectSection,
} = useExtensionContext()
const formName = computed(() => String(form.value.name ?? '').trim())
const formLabel = computed(() => String(form.value.description ?? '').trim() || formName.value)
const initialTab = computed(() => {
  const requested = requestedObjectSection?.value
  if (
    requested?.table === props.table &&
    requested.id === props.id &&
    requested.section === 'rules'
  )
    return 'rules'
  return undefined
})
// A jump from another object (a field's "open the owner form's rules") must land
// on this area: scroll it into view once per request and focus the active tab.
const root = ref<HTMLElement>()
let revealed: object | undefined
watch(
  [root, () => requestedObjectSection?.value],
  async ([element, requested]) => {
    if (!element || !requested || !initialTab.value || revealed === requested) return
    revealed = requested
    await nextTick()
    element.scrollIntoView({ block: 'start' })
    element.querySelector<HTMLElement>('.arco-tabs-tab-active')?.focus({ preventScroll: true })
  },
  { immediate: true, flush: 'post' },
)
</script>
<template>
  <section
    v-if="
      model?.mask.includes('M') && table === 'sys_table' && (!model.name || model.name === table)
    "
    ref="root"
    class="form-settings config-panels"
    aria-label="表单配置"
  >
    <header class="form-settings-heading">
      <h3>表单配置</h3>
      <span v-if="formLabel">{{ formLabel }}</span>
      <code v-if="formName && formName !== formLabel">{{ formName }}</code>
    </header>
    <a-tabs :key="id" :default-active-key="initialTab" size="small" lazy-load>
      <a-tab-pane v-if="id > 0" key="data" title="数据与引用">
        <div class="form-settings-panel">
          <FormSourceSettings :id="id" />
          <ReferenceLabelSettings :id="id" />
        </div>
      </a-tab-pane>
      <a-tab-pane key="presentation" title="页面与输出">
        <div class="form-settings-panel">
          <LayoutExtension />
          <FormPageBindings v-if="id > 0" :id="id" />
          <FormPrintBindings v-if="id > 0" :id="id" />
        </div>
      </a-tab-pane>
      <a-tab-pane key="rules" title="规则与参数">
        <div class="form-settings-panel">
          <ValidationRules :id="id" :table="table" />
          <DuplicateRules :id="id" :table="table" />
          <FieldCalculations :id="id" :table="table" />
        </div>
      </a-tab-pane>
      <a-tab-pane key="process" title="流程与提醒">
        <div class="form-settings-panel">
          <StateSettings :id="id" />
          <TimeRules :id="id" />
        </div>
      </a-tab-pane>
      <a-tab-pane v-if="id > 0" key="system" title="系统设置">
        <div class="form-settings-panel">
          <FormCapabilities :id="id" />
        </div>
      </a-tab-pane>
    </a-tabs>
  </section>
</template>

<style scoped>
.form-settings {
  min-width: 0;
  width: 100%;
}

.form-settings-heading {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px 10px;
  overflow-wrap: anywhere;
}

.form-settings-heading h3 {
  margin: 0;
  font-size: inherit;
}

.form-settings-heading code {
  color: var(--color-text-3);
}

.form-settings-panel {
  display: grid;
  gap: 12px;
  justify-items: start;
  padding: 0 0 12px;
}

.form-settings-panel > section {
  min-width: 0;
  max-width: 100%;
}
</style>
