<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../api'
import ActionToolbar from '../../components/common/ActionToolbar.vue'
import CommandConfirmation from './CommandConfirmation.vue'
import CommandPager from './CommandPager.vue'
import { commandTime } from './systemCommandTypes'

interface OnlineUser {
  id: number
  username: string
  name: string
  sessions: number
  last_active: string | null
  expires: string
  ip: string | null
  terminal: string | null
  can_revoke: boolean
}

interface Users {
  rows: OnlineUser[]
  page: number
  more: boolean
}
const emit = defineEmits<{ executed: []; busy: [value: boolean] }>()
const state = ref<Users>()
const input = ref('')
const query = ref('')
const pending = ref<OnlineUser>()
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const success = ref('')

async function load(page = 1, search = query.value) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    state.value = await api<Users>('/b/commands/LOGINUSER_LIST', 'POST', { query: search, page })
    query.value = search
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
    emit('executed')
  }
}

async function revoke() {
  if (!pending.value || busy.value) return
  busy.value = true
  emit('busy', true)
  error.value = ''
  success.value = ''
  try {
    const report = await api<{ revoked: number }>('/b/commands/LOGINUSER_LIST', 'POST', {
      user_id: pending.value.id,
      confirmed: true,
    })
    const user = pending.value.username
    pending.value = undefined
    success.value = `已撤销 ${user} 的 ${report.revoked} 个会话`
    await load()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
    emit('busy', false)
    emit('executed')
  }
}

onMounted(() => load())
</script>

<template>
  <section aria-label="在线用户" class="command-section">
    <form @submit.prevent="load(1, input.trim())">
      <ActionToolbar>
        <a-input
          v-model="input"
          :input-attrs="{ 'aria-label': '搜索在线用户' }"
          placeholder="搜索账号或姓名"
          allow-clear
          :max-length="100"
        />
        <a-button html-type="submit" :disabled="loading || !!pending">搜索</a-button>
        <a-button :loading="loading" :disabled="!!pending" @click="load(state?.page)">
          刷新
        </a-button>
      </ActionToolbar>
    </form>
    <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
    <a-alert v-if="success" type="success" role="status">{{ success }}</a-alert>
    <p v-if="loading && !state" role="status">正在加载在线用户…</p>
    <a-empty v-if="state && !state.rows.length" description="没有符合条件的在线用户" />
    <ul v-if="state?.rows.length" class="command-user-list">
      <li v-for="user in state.rows" :key="user.id">
        <div class="command-user-heading">
          <div>
            <strong>{{ user.username }}</strong>
            <span>{{ user.name }}</span>
          </div>
          <a-button
            v-if="user.can_revoke"
            size="small"
            status="danger"
            :disabled="loading || !!pending"
            :aria-label="`强制下线 ${user.username}`"
            @click="pending = user"
          >
            强制下线
          </a-button>
        </div>
        <dl>
          <div>
            <dt>有效会话</dt>
            <dd>{{ user.sessions }}</dd>
          </div>
          <div>
            <dt>最近活动</dt>
            <dd>{{ commandTime(user.last_active) }}</dd>
          </div>
          <div>
            <dt>最晚过期</dt>
            <dd>{{ commandTime(user.expires) }}</dd>
          </div>
          <div>
            <dt>连接来源</dt>
            <dd>{{ user.ip ?? '—' }}</dd>
          </div>
        </dl>
        <details v-if="user.terminal">
          <summary>最近使用的终端</summary>
          <p>{{ user.terminal }}</p>
        </details>
        <CommandConfirmation
          v-if="pending?.id === user.id"
          :message="`撤销 ${pending.username} 的所有会话后，该用户需要重新登录。`"
          action="确认强制下线"
          danger
          :busy="busy"
          @cancel="pending = undefined"
          @confirm="revoke"
        />
      </li>
    </ul>
    <CommandPager
      v-if="state"
      :page="state.page"
      :more="state.more"
      :busy="loading || !!pending"
      @page="load($event)"
    />
  </section>
</template>
<style scoped>
form :deep(.arco-input-wrapper) {
  width: min(100%, 260px);
}
</style>
