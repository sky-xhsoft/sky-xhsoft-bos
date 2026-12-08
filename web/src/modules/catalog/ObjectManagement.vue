<script setup lang="ts">
import { confirmDiscard } from '../../components/common/discard'
import { ref, watch } from 'vue'
import { api, type Ref, type User } from '../../api'
import { Modal } from '@arco-design/web-vue'
import { Message } from '../../components/common/messages'
import PermissionMatrix from './PermissionMatrix.vue'
interface Member {
  user_id: number
  username: string
  name: string
  group_id: number
  group: string
  user_grade: number
  group_grade: number
}
const props = defineProps<{ table: string; id: number; effect?: string }>()
const emit = defineEmits<{ refresh: []; ready: [] }>()
const matrix = ref(false)
const matrixEditor = ref<InstanceType<typeof PermissionMatrix>>()
const members = ref<Member[]>([])
const choices = ref<Ref[]>([])
const selected = ref<number>()
const error = ref('')
const active = ref(true)
const allowed = ref(false)

const passwordOpen = ref(false)
const currentPassword = ref('')
const password = ref('')
const confirm = ref('')
const me = ref<User>()
const busy = ref(false)
function closePassword() {
  if (!busy.value)
    confirmDiscard(!!(password.value || confirm.value || currentPassword.value), () => {
      passwordOpen.value = false
    })
}
async function load() {
  allowed.value = false
  error.value = ''
  matrix.value = false
  try {
    const capabilities = await api<Record<string, boolean>>('/b/capabilities')
    if (props.effect === 'identity.password') {
      me.value = await api<User>('/me')
      passwordOpen.value =
        props.table === 'sys_users' &&
        (capabilities['user.resetPassword'] === true || props.id === me.value.id)
      return
    }
    if (props.effect === 'identity.permissions') {
      matrix.value = props.table === 'sys_groups' && capabilities['permission.manage'] === true
    }
    if (!capabilities['user.manageMembership']) return
    const permission = await api<{ allowed: boolean }>(
      `/b/permissions/${props.table}?operation=modify&id=${props.id}`,
    )
    if (!permission.allowed) return
    const data = await api<{ rows: Member[]; active: boolean }>(
      `/b/${props.table}/${props.id}/memberships`,
    )
    members.value = data.rows
    active.value = data.active
    allowed.value = true
    if (props.effect) return
    choices.value = await api<Ref[]>(`/b/${props.table}/${props.id}/membership-choices`)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    emit('ready')
  }
}
watch(() => [props.table, props.id], load, { immediate: true })
async function membership(add: boolean, member?: Member) {
  error.value = ''
  busy.value = true
  try {
    const user = member?.user_id ?? (props.table === 'sys_users' ? props.id : selected.value)
    const group = member?.group_id ?? (props.table === 'sys_groups' ? props.id : selected.value)
    if (!user || !group) throw new Error('请选择成员')
    await api('/b/memberships', 'PUT', { user_id: user, group_id: group, add })
    selected.value = undefined
    await load()
    Message.success('保存成功，已生效')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function changeActive() {
  Modal.confirm({
    title: active.value ? '确认作废？' : '确认恢复？',
    content:
      props.table === 'sys_users'
        ? '作废会撤销该用户的会话；恢复后需要重新登录。'
        : '作废后该组的目录授权立即失效；恢复后立即生效。',
    onOk: async () => {
      try {
        await api(`/b/${props.table}/${props.id}/active`, 'PUT', { active: !active.value })
        await load()
        emit('refresh')
      } catch (e) {
        error.value = (e as Error).message
        throw e
      }
    },
  })
}
async function changePassword() {
  busy.value = true
  error.value = ''
  try {
    await api(`/b/users/${props.id}/password`, 'POST', {
      current_password: currentPassword.value,
      password: password.value,
      confirm: confirm.value,
    })
    passwordOpen.value = false
    currentPassword.value = ''
    password.value = ''
    confirm.value = ''
    Message.success('密码修改成功！旧会话已撤销')
    if (props.id === me.value?.id) window.dispatchEvent(new Event('xhsky-session-expired'))
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="b-object-management">
    <a-alert v-if="error" type="error">{{ error }}</a-alert>
    <div v-if="!effect" class="b-object-buttons">
      <a-button v-if="allowed" :status="active ? 'warning' : 'normal'" @click="changeActive">
        {{ active ? '作废' : '恢复' }}
      </a-button>
    </div>
    <section v-if="allowed && !effect" class="b-members" aria-label="组成员">
      <h3>{{ table === 'sys_groups' ? '组成员' : '所属组' }}</h3>
      <div class="b-member-add">
        <select v-model="selected" aria-label="选择成员">
          <option :value="undefined">请选择</option>
          <option v-for="item in choices" :key="item.id" :value="item.id">{{ item.label }}</option>
        </select>
        <a-button :disabled="!selected" :loading="busy" @click="membership(true)">
          添加成员
        </a-button>
      </div>
      <div class="b-members-scroll">
        <table>
          <thead>
            <tr>
              <th>用户</th>
              <th>用户组</th>
              <th>用户级别</th>
              <th>组级别</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="member in members" :key="member.user_id + '-' + member.group_id">
              <td>{{ member.name || member.username }}</td>
              <td>{{ member.group }}</td>
              <td>{{ member.user_grade }}</td>
              <td>{{ member.group_grade }}</td>
              <td>
                <a-button type="text" status="danger" @click="membership(false, member)">
                  移除成员
                </a-button>
              </td>
            </tr>
            <tr v-if="!members.length"><td colspan="5">暂无成员关系</td></tr>
          </tbody>
        </table>
      </div>
    </section>
    <a-modal
      :visible="matrix"
      width="min(1320px, calc(100vw - 24px))"
      :footer="false"
      :hide-title="true"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      body-class="b-matrix-modal-body"
      :mask-closable="false"
      @cancel="matrixEditor?.requestClose()"
    >
      <PermissionMatrix
        v-if="matrix"
        ref="matrixEditor"
        :group-id="id"
        :member-count="members.length"
        @close="matrix = false"
      />
    </a-modal>
    <a-modal
      :visible="passwordOpen"
      :mask-closable="false"
      title="修改密码"
      width="var(--density-dialog-small)"
      :modal-style="{ maxWidth: 'calc(100vw - 24px)' }"
      :footer="true"
      @cancel="closePassword"
    >
      <a-form
        :model="{ password, confirm, currentPassword }"
        layout="vertical"
        @submit-success="changePassword"
      >
        <a-alert v-if="error" type="error">{{ error }}</a-alert>
        <a-form-item v-if="me?.id === id" label="当前密码">
          <a-input-password v-model="currentPassword" autocomplete="current-password" />
        </a-form-item>
        <a-form-item label="新密码" help="12到72字节">
          <a-input-password v-model="password" autocomplete="new-password" />
        </a-form-item>
        <a-form-item label="确认新密码">
          <a-input-password v-model="confirm" autocomplete="new-password" />
        </a-form-item>
      </a-form>
      <template #footer>
        <a-button :disabled="busy" @click="closePassword">取消</a-button>
        <a-button type="primary" :loading="busy" @click="changePassword">确定修改密码</a-button>
      </template>
    </a-modal>
  </div>
</template>
<style scoped>
:global(.b-matrix-modal-body) {
  padding: 0;
}
.b-object-buttons,
.b-member-add {
  display: flex;
  gap: var(--density-gap);
  flex-wrap: wrap;
  margin: var(--density-gap) 0;
}
.b-members {
  border: 1px solid var(--color-border-2);
  padding: var(--density-gap);
  margin: var(--density-gap) 0;
}
.b-members-scroll {
  overflow: auto;
}
table {
  border-collapse: collapse;
  width: 100%;
  min-width: 420px;
}
th,
td {
  border: 1px solid var(--color-border-2);
  text-align: left;
  padding: var(--density-gap);
}
select {
  padding: var(--density-gap);
  border: 1px solid var(--color-border-3);
  min-width: 180px;
  max-width: 100%;
}
</style>
