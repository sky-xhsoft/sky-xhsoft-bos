<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../../api'
import CommandBindings from './CommandBindings.vue'
import ActionToolbar from '../../components/common/ActionToolbar.vue'
import SystemCommandDialog from './SystemCommandDialog.vue'
import {
  commandOutcome,
  commandStatus,
  commandTime,
  type Command,
  type MetadataRecord,
} from './systemCommandTypes'

const emit = defineEmits<{ jump: [record: MetadataRecord] }>()
const commands = ref<Command[]>()
const manageBindings = ref(false)
const error = ref('')
const loading = ref(false)
const selected = ref<Command>()
let request = 0

async function load() {
  const version = ++request
  loading.value = true
  error.value = ''
  try {
    const result = await api<{ commands: Command[]; manage_bindings?: boolean }>(
      '/b/catalog/sys_syscommand',
    )
    if (version === request) {
      commands.value = result.commands
      manageBindings.value = !!result.manage_bindings
    }
  } catch (e) {
    if (version === request) error.value = (e as Error).message
  } finally {
    if (version === request) loading.value = false
  }
}

function jump(record: MetadataRecord) {
  selected.value = undefined
  emit('jump', record)
}

onMounted(load)
</script>

<template>
  <section class="b-command-panel" aria-label="系统命令列表">
    <ActionToolbar class="b-command-toolbar">
      <a-button :loading="loading" @click="load">刷新</a-button>
    </ActionToolbar>
    <CommandBindings v-if="manageBindings" />
    <p v-if="loading && !commands" role="status">正在读取系统命令…</p>
    <a-alert v-if="error" type="error" role="alert">{{ error }}</a-alert>
    <a-empty v-if="commands && !commands.length" description="没有获授权的系统命令" />
    <ul v-if="commands?.length" class="b-command-list">
      <li v-for="command in commands" :key="command.id" :data-command="command.name">
        <div class="b-command-name">
          <a-button type="text" @click="selected = command">{{ command.label }}</a-button>
          <a-tag :color="commandStatus[command.status].color">
            {{ commandStatus[command.status].label }}
          </a-tag>
        </div>
        <p>{{ command.reason }}</p>
        <div class="b-command-last">
          <small>最近执行</small>
          <span v-if="command.last">
            {{ commandOutcome(command.last.status) }} ·
            <time :datetime="command.last.at">{{ commandTime(command.last.at) }}</time>
          </span>
          <span v-else>暂无</span>
        </div>
      </li>
    </ul>
    <SystemCommandDialog
      v-if="selected"
      :key="selected.id"
      :command="selected"
      @close="selected = undefined"
      @executed="load"
      @jump="jump"
    />
  </section>
</template>
