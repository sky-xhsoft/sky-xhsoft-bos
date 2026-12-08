<script setup lang="ts">
import { computed, inject, ref } from 'vue'
import { extensionContext } from '../../views/extensionContext'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
type Binding = {
  id: number
  slot: string
  component_key: string
  props: Record<string, string | number>
  priority: number
  isactive: string
  version: string
}
type Settings = { bindings: Binding[]; components: Record<string, string> }
const context = inject(extensionContext, undefined)
const pageURL = computed(() => String(context?.editor.form.value.url ?? '').trim())
const pageBindings = computed(() => settings.value?.bindings.filter((b) => b.slot === 'page') ?? [])
const activePage = computed(() => pageBindings.value.find((b) => b.isactive === 'Y'))
const extensionBindings = computed(
  () => settings.value?.bindings.filter((b) => b.slot !== 'page') ?? [],
)
const settings = ref<Settings>()
const draft = ref<Binding>()
const busy = ref(false)
const error = ref('')
const path = () => `/forms/${props.id}/ui-bindings`
const slots: Record<string, string> = {
  notice: '说明',
  'object-title': '对象标题',
  page: '受管页面',
  'object-fields': '对象字段',
  'object-actions': '对象操作',
  'object-toolbar': '对象工具栏',
  'object-details': '对象详情',
  'one-to-one': '一对一明细',
  'list-after': '列表下方',
  'list-body': '列表主体',
  toolbar: '列表工具栏',
}
const fields: Record<string, string> = {
  source_id: '来源表单',
  title_id: '标题字段',
  link_id: '链接字段',
  icon_id: '图标字段',
  active_id: '启用字段',
  sort_id: '排序字段',
}
const options = computed(
  () => settings.value?.components[draft.value?.component_key || '']?.split(' ') || [],
)
async function open() {
  busy.value = true
  error.value = ''
  try {
    settings.value = await api<Settings>(path())
    draft.value = undefined
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function componentChanged() {
  const b = draft.value!
  b.slot = options.value[0] || ''
  b.props =
    b.component_key === 'text'
      ? { text: '' }
      : b.component_key === 'config-cache'
        ? { operation: 'clear-config' }
        : {}
}
function edit(b?: Binding) {
  draft.value = b
    ? { ...b, props: { ...b.props } }
    : {
        id: 0,
        slot: 'notice',
        component_key: 'text',
        props: { text: '' },
        priority: 100,
        isactive: 'Y',
        version: '',
      }
}
async function save() {
  busy.value = true
  error.value = ''
  try {
    const b = draft.value!
    await api(path(), 'PUT', {
      id: b.id,
      slot: b.slot,
      component_key: b.component_key,
      priority: b.priority,
      props: b.props,
      isactive: b.isactive,
      version: b.version,
    })
    await open()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="页面与扩展">
    <button type="button" :disabled="busy" @click="open">页面与扩展</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <fieldset v-if="settings" :disabled="busy">
      <legend>页面与扩展草稿</legend>
      <p>
        本区维护表单页面与组件插槽；对象布局、列表样式和默认视图在布局设置维护。菜单、子系统首页、动作页面和普通行链接各有独立入口。
      </p>
      <aside aria-label="页面目标来源">
        <p v-if="pageURL">当前表单 URL 字段：{{ pageURL }}。可解析的页面目标优先于 page 绑定。</p>
        <p v-if="activePage">
          当前绑定草稿：{{ activePage.component_key }}
          <template v-if="activePage.props.target_id">
            · 目标表单 ID {{ activePage.props.target_id }}
          </template>
          （来源：page 插槽）。
        </p>
        <p v-else>当前绑定草稿未指定启用的页面目标。</p>
        <p>
          草稿发布后生效；运行中的页面取决于已发布配置。普通网址与相对路径不等同于注册页面；page
          绑定与 URL 并存时保持现有兼容规则。
        </p>
      </aside>
      <template v-if="!draft">
        <h4>表单页面（page 插槽）</h4>
        <p v-if="!pageBindings.length">尚无页面绑定。</p>
        <button v-for="b in pageBindings" :key="b.id" type="button" @click="edit(b)">
          {{ slots[b.slot] }} · {{ b.component_key }}（{{ b.priority
          }}{{ b.isactive === 'N' ? '，停用' : '' }}）
        </button>
        <h4>组件扩展插槽</h4>
        <button v-for="b in extensionBindings" :key="b.id" type="button" @click="edit(b)">
          {{ slots[b.slot] }} · {{ b.component_key }}（{{ b.priority
          }}{{ b.isactive === 'N' ? '，停用' : '' }}）
        </button>
        <button type="button" @click="edit()">添加绑定</button>
      </template>
      <template v-else>
        <label>
          组件
          <select v-model="draft.component_key" :disabled="!!draft.id" @change="componentChanged">
            <option v-for="(_, key) in settings.components" :key="key" :value="key">
              {{ key }}
            </option>
          </select>
        </label>
        <label>
          插槽
          <select v-model="draft.slot" :disabled="!!draft.id">
            <option v-for="slot in options" :key="slot" :value="slot">{{ slots[slot] }}</option>
          </select>
        </label>
        <label v-if="draft.component_key === 'text'">
          显示文本
          <textarea
            v-model="draft.props.text"
            :maxlength="draft.slot === 'object-title' ? 120 : 1000"
          />
        </label>
        <template v-if="draft.component_key === 'download-tools'">
          <label v-for="(caption, key) in fields" :key="key">
            {{ caption }} ID
            <input v-model.number="draft.props[key]" type="number" min="1" />
          </label>
        </template>
        <label v-if="draft.component_key === 'managed-page'">
          受管页面的目标表单 ID
          <input v-model.number="draft.props.target_id" type="number" min="1" />
        </label>
        <label v-if="draft.component_key === 'table-sql'">
          关系 ID
          <input v-model.number="draft.props.relation_id" type="number" min="1" />
        </label>
        <span v-if="draft.component_key === 'config-cache'">受管操作 · 刷新配置缓存</span>
        <label>
          显示顺序
          <input v-model.number="draft.priority" type="number" />
        </label>
        <label>
          <input v-model="draft.isactive" type="checkbox" true-value="Y" false-value="N" />
          启用
        </label>
        <button type="button" class="config-primary" @click="save">保存草稿</button>
        <button type="button" @click="draft = undefined">取消</button>
      </template>
    </fieldset>
  </section>
</template>
