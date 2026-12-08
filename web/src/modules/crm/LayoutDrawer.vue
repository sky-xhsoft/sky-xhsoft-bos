<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '../../api'
import { effective, inherited, normalize, title, type PortalLayout, type Widget } from './layout'
const props = defineProps<{ portal: number; layout: PortalLayout }>()
const emit = defineEmits<{ close: []; saved: [PortalLayout] }>()
const scope = ref(0)
const draft = ref(effective(props.layout))
const reset = ref(false)
const busy = ref(false)
const error = ref('')
const dragged = ref<Widget>()
watch(scope, () => {
  draft.value = scope.value
    ? normalize(props.layout.roles.find((r) => r.id === scope.value)?.components)
    : effective(props.layout)
  reset.value = false
  error.value = ''
})
function move(from: Widget, to: Widget) {
  const items = draft.value
  const i = items.findIndex((item) => item.key === from),
    j = items.findIndex((item) => item.key === to)
  if (i < 0 || j < 0 || i === j) return
  items.splice(j, 0, ...items.splice(i, 1))
  reset.value = false
}
function restore() {
  draft.value = normalize(scope.value ? undefined : inherited(props.layout))
  reset.value = true
}
async function save() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const path = `/a/portal/${props.portal}/layout`
    const previous = scope.value
      ? props.layout.roles.find((r) => r.id === scope.value)?.components
      : props.layout.personal
    await api(path + (scope.value ? `?group=${scope.value}` : ''), reset.value ? 'DELETE' : 'PUT', {
      previous: previous ?? null,
      components: reset.value ? undefined : draft.value,
    })
    emit('saved', await api<PortalLayout>(path))
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <a-drawer
    visible
    title="首页布局设置"
    width="min(400px, 100vw)"
    :mask-closable="!busy"
    :closable="!busy"
    @cancel="!busy && emit('close')"
  >
    <fieldset class="crm-settings" :disabled="busy">
      <label>
        适用于
        <select v-model.number="scope">
          <option :value="0">个人布局</option>
          <template v-if="layout.manage_roles">
            <option v-for="role in layout.roles" :key="role.id" :value="role.id">
              角色：{{ role.name }}（默认布局）
            </option>
          </template>
        </select>
      </label>
      <p>个人布局优先。拖动调整顺序，也可用方向键上下移动。</p>
      <div
        v-for="(item, index) in draft"
        :key="item.key"
        class="crm-setting"
        @dragover.prevent
        @drop.prevent="dragged && move(dragged, item.key)"
      >
        <button
          type="button"
          draggable="true"
          :aria-label="'移动' + title(item.key)"
          @dragstart="dragged = item.key"
          @dragend="dragged = undefined"
          @keydown.up.prevent="index && move(item.key, draft[index - 1]!.key)"
          @keydown.down.prevent="index + 1 < draft.length && move(item.key, draft[index + 1]!.key)"
        >
          ⠿
        </button>
        <strong>{{ title(item.key) }}</strong>
        <select
          v-model.number="item.width"
          :aria-label="title(item.key) + '宽度'"
          @change="reset = false"
        >
          <option v-for="n in 12" :key="n" :value="n">{{ n }} 栏</option>
        </select>
        <input
          v-model="item.visible"
          type="checkbox"
          role="switch"
          :aria-label="'显示' + title(item.key)"
          @change="reset = false"
        />
      </div>
    </fieldset>
    <p v-if="error" role="alert">{{ error }}</p>
    <template #footer>
      <footer class="crm-toolbar">
        <button type="button" :disabled="busy" @click="restore">恢复默认</button>
        <span class="crm-spacer"></span>
        <button :disabled="busy" @click="emit('close')">取消</button>
        <button class="crm-primary" :disabled="busy" @click="save">保存布局</button>
      </footer>
    </template>
  </a-drawer>
</template>
