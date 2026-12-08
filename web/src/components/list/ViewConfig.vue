<script setup lang="ts">
// Original qlc.jsp (切换视图, 956 x 570): one link per view; clicking a name makes it the
// user's view for this table (QueryListConfig_SavePreference) and reloads the list.
// “修改” / “新增” open querydef.jsp (ViewEditor); closing it reloads this list.
import { computed, ref } from 'vue'
import ViewEditor from './ViewEditor.vue'
import { api, type Layout, type Model } from '../../api'
import { Message } from '../common/messages'
const props = defineProps<{ visible: boolean; model: Model; current?: number }>()
const emit = defineEmits<{
  'update:visible': [value: boolean]
  apply: [id: number]
  refresh: [id?: number]
}>()
const editorOpen = ref(false)
const editing = ref<Layout>()
const creating = ref(false)
const busy = ref(false)
const error = ref('')
/** Stored views first, the standard view (id 0) last without “修改”, as qlc.jsp lists them. */
const views = computed(() => [
  ...props.model.layouts.filter((l) => l.id !== 0),
  ...props.model.layouts.filter((l) => l.id === 0),
])
const standard = computed(() => props.model.layouts.find((l) => l.id === 0))
async function switchView(view: Layout) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await api(`/views/${props.model.name}`, 'POST', { default_id: view.id })
    Message.success('当前视图：' + view.name)
    emit('apply', view.id)
    emit('update:visible', false)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
/** qlc.modify(id); 新增 is modify(-1): the standard view, saved through 另存为. */
function modify(view?: Layout) {
  creating.value = !view
  editing.value = view ?? standard.value ?? props.model.layouts.find((l) => l.id === props.current)
  editorOpen.value = true
}
/** querydef saves/closes reload the view list but keep the list on its current view. */
function editorClosed() {
  const current = props.model.layouts.some((l) => l.id === props.current)
  emit('refresh', current ? props.current : undefined)
}
</script>
<template>
  <a-modal
    role="dialog"
    aria-modal="true"
    :visible="visible"
    title="切换视图"
    width="min(956px, calc(100vw - 24px))"
    :footer="false"
    modal-class="view-switch-modal"
    @cancel="emit('update:visible', false)"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <p class="view-switch-intro">
      每个视图包含有不同的查询条件，列表字段和排序定义，点击下面的链接完成切换。您当前使用的模板用
      <span class="view-current-mark" aria-label="当前">✓</span>
      标记
    </p>
    <ul class="view-switch-list" aria-label="视图">
      <li v-for="view in views" :key="view.id">
        --
        <span v-if="view.id === current" class="view-current-mark" aria-label="当前">✓</span>
        <a href="#" :aria-current="view.id === current" @click.prevent="switchView(view)">
          {{ view.id === 0 ? '标准视图' : view.name }}
        </a>
        <template v-if="view.id !== 0">
          (
          <a href="#" :aria-label="'修改 ' + view.name" @click.prevent="modify(view)">修改</a>
          )
        </template>
      </li>
    </ul>
    <div class="view-switch-actions">
      <a-button @click="modify()">新增</a-button>
      <a-button @click="emit('update:visible', false)">关闭</a-button>
    </div>
  </a-modal>
  <ViewEditor
    v-model:visible="editorOpen"
    :model="model"
    :initial="editing"
    :create="creating"
    @saved="editorClosed"
    @closed="editorClosed"
  />
</template>
<style scoped>
.view-switch-intro {
  margin: 4px 0 12px;
}
.view-switch-list {
  margin: 0 0 16px;
  padding: 0 0 0 16px;
  list-style: none;
  line-height: 2;
}
.view-current-mark {
  color: rgb(var(--success-6));
  font-weight: 600;
}
.view-switch-actions {
  display: flex;
  gap: 8px;
}
</style>
