<script setup lang="ts">
import NotificationSources from './NotificationSources.vue'
import { confirmDiscard } from '../../components/common/discard'
import { preventSelectLabelActivation } from './interaction'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Message } from '../../components/common/messages'
import { api } from '../../api'
import { playAlertSound } from '../../components/common/alertSound'
import { applyOptions, loadOptions, resetOptions, userOptions, type Options } from './options'
const visible = ref(false)
const passwordVisible = ref(false)
const draft = ref<Record<string, string>>({})
const error = ref('')
const saving = ref(false)
const password = ref({ old_password: '', password1: '', password2: '' })
// The error tone is the option shown with display type "sound".
function errorSound() {
  const option = userOptions.definitions.find((d) => d.display_type === 'sound')
  playAlertSound(option ? userOptions.values[option.name] : undefined)
}
async function open() {
  error.value = ''
  try {
    await loadOptions()
    draft.value = { ...userOptions.values }
    visible.value = true
  } catch (e) {
    Message.error((e as Error).message)
  }
}
function closeOptions() {
  if (!saving.value)
    confirmDiscard(JSON.stringify(draft.value) !== JSON.stringify(userOptions.values), () => {
      visible.value = false
    })
}
async function save() {
  saving.value = true
  error.value = ''
  try {
    const value = await api<Options>('/c/me/options', 'PATCH', {
      values: draft.value,
      version: userOptions.version,
    })
    applyOptions(value)
    visible.value = false
    Message.success('设置已保存')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    saving.value = false
  }
}
async function changePassword() {
  if (password.value.password1 !== password.value.password2) {
    error.value = '两次新密码不一致'
    return
  }
  saving.value = true
  try {
    await api('/c/me/password', 'POST', password.value)
    password.value = { old_password: '', password1: '', password2: '' }
    passwordVisible.value = false
    window.dispatchEvent(new Event('xhsky-session-expired'))
    Message.success('密码已修改，请重新登录')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    saving.value = false
  }
}
function openPassword() {
  confirmDiscard(JSON.stringify(draft.value) !== JSON.stringify(userOptions.values), () => {
    visible.value = false
    error.value = ''
    password.value = { old_password: '', password1: '', password2: '' }
    passwordVisible.value = true
  })
}
function closePassword() {
  if (!saving.value)
    confirmDiscard(Object.values(password.value).some(Boolean), () => {
      passwordVisible.value = false
    })
}

// Groups (SYS_OPTION_GROUP) and the options' group keys, units, hints and display
// types come from the server, which lists options in their configured order.
const groups = computed(() =>
  (userOptions.groups ?? [])
    .map((group) => ({
      ...group,
      items: userOptions.definitions.filter((d) => d.group_key === group.key),
    }))
    .filter((group) => group.items.length),
)
// Display type "check" is a switch storing Y / N.
const isSwitch = (d: { display_type?: string }) => d.display_type === 'check'
// Choices become select options, typed for the picker.
function choiceOptions(d: {
  choices?: Record<string, string>
}): { value: string; label: string }[] {
  return Object.entries(d.choices ?? {}).map(([value, label]) => ({ value, label }))
}
// A legacy alias in the draft stays unchanged; the server prefers the edited name.
const isOn = (d: { name: string }) => draft.value[d.name] === 'Y'
function setOn(d: { name: string }, on: boolean) {
  draft.value[d.name] = on ? 'Y' : 'N'
}
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(userOptions.values))
const selected = ref<string>()
const active = computed(() => selected.value ?? groups.value[0]?.key)
const body = ref<HTMLElement>()
function jump(key: string) {
  selected.value = key
  body.value
    ?.querySelector(`[data-group="${key}"]`)
    ?.scrollIntoView({ block: 'start', behavior: 'smooth' })
}

onMounted(async () => {
  window.addEventListener('xhsky-api-error', errorSound)
  try {
    if (!userOptions.definitions.length) await loadOptions()
  } catch {
    error.value = '设置读取失败，请重试'
  }
})
onUnmounted(() => {
  resetOptions()
  window.removeEventListener('xhsky-api-error', errorSound)
})
</script>
<template>
  <a-button type="text" size="small" @click="open">设置</a-button>
  <a-modal
    :visible="visible"
    title="设置"
    modal-class="c-options-modal"
    width="1080px"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    :mask-closable="false"
    :footer="true"
    @cancel="closeOptions"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div class="c-settings">
      <nav class="c-settings-nav" aria-label="设置分组">
        <div class="c-settings-title">设置</div>
        <div class="c-settings-hint">个人偏好与账户</div>
        <button
          v-for="group in groups"
          :key="group.key"
          type="button"
          class="c-settings-link"
          :class="{ active: active === group.key }"
          @click="jump(group.key)"
        >
          {{ group.title }}
        </button>
        <button
          type="button"
          class="c-settings-link"
          :class="{ active: active === 'account' }"
          @click="jump('account')"
        >
          账户安全
        </button>
      </nav>
      <div ref="body" class="c-settings-body">
        <NotificationSources v-if="visible" />
        <section
          v-for="group in groups"
          :key="group.key"
          class="c-settings-group"
          :data-group="group.key"
        >
          <header>
            <h3>{{ group.title }}</h3>
            <small>{{ group.hint }}</small>
          </header>
          <div
            v-for="definition in group.items"
            :key="definition.name"
            class="c-settings-row"
            @click="preventSelectLabelActivation"
          >
            <div class="c-settings-text">
              <strong>
                {{ definition.label }}
                <b v-if="definition.required">*</b>
              </strong>
              <small>{{ definition.hint || definition.comments }}</small>
            </div>
            <div class="c-settings-control">
              <a-switch
                v-if="isSwitch(definition)"
                :model-value="isOn(definition)"
                :aria-label="definition.label"
                @change="setOn(definition, $event === true)"
              />
              <template v-else-if="definition.choices">
                <a-select
                  v-model="draft[definition.name]"
                  popup-container=".c-options-modal"
                  :aria-label="definition.label"
                  :options="choiceOptions(definition)"
                />
                <a-button
                  v-if="definition.display_type === 'sound'"
                  type="text"
                  @click="playAlertSound(draft[definition.name])"
                >
                  试听
                </a-button>
              </template>
              <a-input
                v-else
                v-model="draft[definition.name]"
                :max-length="definition.length"
                :input-attrs="{ 'aria-label': definition.label }"
              >
                <template v-if="definition.unit" #suffix>
                  {{ definition.unit }}
                </template>
              </a-input>
            </div>
          </div>
        </section>
        <section class="c-settings-group" data-group="account">
          <header>
            <h3>账户安全</h3>
            <small>修改密码后，所有会话失效，需要重新登录</small>
          </header>
          <div class="c-settings-row">
            <div class="c-settings-text">
              <strong>登录密码</strong>
              <small>新密码 12 至 72 字节</small>
            </div>
            <div class="c-settings-control">
              <a-button :disabled="saving" @click="openPassword">修改密码</a-button>
            </div>
          </div>
        </section>
      </div>
    </div>
    <template #footer>
      <div class="dialog-actions">
        <span v-if="dirty" class="c-settings-dirty">有未保存的修改</span>
        <span class="c-settings-spacer" />
        <a-button :disabled="saving" @click="closeOptions">取消</a-button>
        <a-button type="primary" :loading="saving" @click="save">确定</a-button>
      </div>
    </template>
  </a-modal>
  <a-modal
    :visible="passwordVisible"
    :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
    title="修改密码"
    width="var(--density-dialog-small)"
    :mask-closable="false"
    :footer="true"
    @cancel="closePassword"
    @close="password = { old_password: '', password1: '', password2: '' }"
  >
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <form class="c-options" @submit.prevent="changePassword">
      <label>
        <span>当前密码</span>
        <a-input-password
          v-model="password.old_password"
          :input-attrs="{ 'aria-label': '当前密码' }"
          autocomplete="current-password"
        />
      </label>
      <label>
        <span>新密码</span>
        <a-input-password
          v-model="password.password1"
          :input-attrs="{ 'aria-label': '新密码' }"
          autocomplete="new-password"
        />
      </label>
      <label>
        <span>确认新密码</span>
        <a-input-password
          v-model="password.password2"
          :input-attrs="{ 'aria-label': '确认新密码' }"
          autocomplete="new-password"
        />
      </label>
      <small>新密码12至72字节。修改成功后所有会话失效，需要重新登录。</small>
    </form>
    <template #footer>
      <div class="dialog-actions">
        <a-button @click="closePassword">取消</a-button>
        <a-button type="primary" :loading="saving" @click="changePassword">保存密码</a-button>
      </div>
    </template>
  </a-modal>
</template>
<style scoped>
.c-settings {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 16px;
  font-family: 'Noto Sans SC', Inter, 'PingFang SC', 'Microsoft YaHei', sans-serif;
  max-height: 68vh;
}
.c-settings-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 0;
  border-right: 1px solid var(--color-border-2);
}
.c-settings-title {
  font-size: 18px;
  font-weight: 600;
}
.c-settings-hint {
  margin-bottom: 10px;
  font-size: 12px;
  color: var(--color-text-3);
}
.c-settings-link {
  padding: 8px 12px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--color-text-1);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.c-settings-link:hover {
  background: var(--color-fill-2);
}
.c-settings-link.active {
  background: var(--color-primary-light-1);
  color: var(--color-primary-6);
}
.c-settings-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow: auto;
  padding-right: 4px;
}
.c-settings-group {
  padding: 10px 16px 4px;
  border: 1px solid var(--color-border-2);
  border-radius: 3px;
  background: var(--color-bg-2);
}
.c-settings-group header {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-bottom: 6px;
}
.c-settings-group h3 {
  margin: 0;
  font-size: 15px;
}
.c-settings-group small,
.c-settings-text small {
  color: var(--color-text-3);
}
.c-settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 8px 0;
  border-top: 1px solid var(--color-border-1);
}
.c-settings-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.c-settings-text strong {
  font-weight: 500;
}
.c-settings-text b {
  color: #f53f3f;
}
.c-settings-control {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}
.c-settings-control :deep(.arco-input-wrapper),
.c-settings-control :deep(.arco-select) {
  width: 160px;
}
.c-settings-dirty {
  font-size: 12px;
  color: rgb(var(--orange-6));
}
.c-settings-spacer {
  flex: 1;
}
.c-options {
  display: grid;
  gap: 14px;
  padding: 8px 0;
}
.c-options label {
  display: grid;
  grid-template-columns: minmax(150px, 1fr) minmax(120px, 1fr);
  gap: 8px;
  align-items: center;
}
.c-options small {
  color: var(--color-text-3);
  grid-column: 1 / -1;
}
.c-options b {
  color: #f53f3f;
}
.c-dialog-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: flex-end;
  margin-top: 12px;
}
@media (max-width: 720px) {
  .c-settings {
    grid-template-columns: 1fr;
    max-height: none;
  }
  .c-settings-nav {
    flex-direction: row;
    flex-wrap: wrap;
    border-right: 0;
    border-bottom: 1px solid var(--color-border-2);
  }
  .c-options label {
    grid-template-columns: 1fr;
  }
}
</style>
