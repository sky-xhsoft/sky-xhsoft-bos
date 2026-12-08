<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'

const props = defineProps<{ id: number }>()
type Role = {
  key: string
  form: string
  inputs: string
  minimum_access: string
  operations?: string
  parent?: string
  foreign_key?: string
  relation_id?: number
  enabled: boolean
}
type Defaults = Record<string, Record<string, string | number>>
type Profile = {
  id: number
  profile_key: string
  directory_parent_id: number | null
  display_defaults: Defaults
  enabled: boolean
  version: string
}
type Settings = { role: Role | null; profiles: Profile[]; selected: number | null }
const settings = ref<Settings>()
const section = ref<'role' | 'profile'>()
const draft = ref<Profile>()
const json = ref('')
const error = ref('')
const busy = ref(false)
const path = () => `/forms/${props.id}/system-capabilities`
async function open(value: 'role' | 'profile') {
  section.value = value
  settings.value = undefined
  draft.value = undefined
  error.value = ''
  busy.value = true
  try {
    settings.value = await api<Settings>(path())
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function edit(profile?: Profile) {
  draft.value = profile
    ? { ...profile }
    : {
        id: 0,
        profile_key: '',
        directory_parent_id: null,
        display_defaults: {},
        enabled: true,
        version: '',
      }
  json.value = JSON.stringify(draft.value.display_defaults, null, 2)
}
async function save() {
  if (!draft.value) return
  error.value = ''
  busy.value = true
  try {
    const display_defaults = JSON.parse(json.value)
    await api(path(), 'PUT', {
      ...draft.value,
      directory_parent_id: draft.value.directory_parent_id || null,
      display_defaults,
    })
    await open('profile')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="表单能力与默认值">
    <button type="button" :disabled="busy" @click="open('role')">系统角色</button>
    <button type="button" :disabled="busy" @click="open('profile')">新建表单模板</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="settings && section === 'role'">
      <dl v-if="settings.role">
        <dt>受保护角色（只读）</dt>
        <dd>{{ settings.role.key }}（{{ settings.role.form }}）</dd>
        <dt>输入与操作约束</dt>
        <dd>{{ settings.role.inputs }}</dd>
        <dt>最低权限</dt>
        <dd>{{ settings.role.minimum_access }}</dd>
        <template v-if="settings.role.parent">
          <dt>主表与关联字段</dt>
          <dd>
            {{ settings.role.parent }} / {{ settings.role.foreign_key }}（关系
            {{ settings.role.relation_id }}）
          </dd>
        </template>
        <template v-if="settings.role.operations">
          <dt>已登记回调</dt>
          <dd>{{ settings.role.operations }}</dd>
        </template>
        <dt>绑定状态</dt>
        <dd>{{ settings.role.enabled ? '已启用' : '绑定缺失或已停用' }}</dd>
      </dl>
      <p v-else>此表单没有登记系统角色。</p>
    </template>
    <fieldset v-if="settings && section === 'profile'" :disabled="busy">
      <legend>全局新建表单模板</legend>
      <p>模板用于创建表单定义。业务记录的字段缺省值在对应字段上维护。</p>
      <template v-if="!draft">
        <button
          v-for="profile in settings.profiles"
          :key="profile.id"
          type="button"
          @click="edit(profile)"
        >
          {{ profile.profile_key }}{{ profile.enabled ? '' : '（停用）'
          }}{{ profile.id === settings.selected ? '（本表选用）' : '' }}
        </button>
        <button type="button" @click="edit()">新增模板</button>
      </template>
      <template v-else>
        <label>
          模板键
          <input v-model="draft.profile_key" :disabled="draft.id > 0" />
        </label>
        <label>
          目录上级类别编号
          <input
            v-model.number="draft.directory_parent_id"
            type="number"
            min="1"
            placeholder="沿用新表类别"
          />
        </label>
        <label>
          标准列展示属性
          <textarea v-model="json" rows="6"></textarea>
        </label>
        <p>可设置标准字段的 description、displaywidth、displayrows 和 displaycols。</p>
        <label>
          <input v-model="draft.enabled" type="checkbox" />
          启用模板
        </label>
        <button type="button" class="config-primary" @click="save">保存草稿</button>
        <button type="button" @click="draft = undefined">取消</button>
      </template>
    </fieldset>
  </section>
</template>
