<script setup lang="ts">
import { ref, watch } from 'vue'
import { pivotMembers, toggleMember, type Member, type MemberSelection } from './reportPivot'

const props = defineProps<{
  id: number
  run: string
  field: number
  selection?: MemberSelection
  page?: boolean
}>()
const emit = defineEmits<{ change: [selection: MemberSelection] }>()
const query = ref('')
const items = ref<Member[]>([])
const loading = ref(false)
const more = ref(false)
const error = ref('')
const all: MemberSelection = { exclude: true, values: [] }
const draft = ref<MemberSelection>(props.selection ?? all)
const memberLabel = (value: Member) =>
  value === null ? '(空值)' : value === '' ? '(空字符串)' : value
const selected = (value: Member) => draft.value.exclude !== draft.value.values.includes(value)
watch(
  query,
  (search, _, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    error.value = ''
    items.value = []
    more.value = false
    loading.value = true
    void pivotMembers(props.id, props.run, props.field, search, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        items.value = data.items
        more.value = data.more
      })
      .catch((e: Error) => {
        if (!controller.signal.aborted) error.value = e.message
      })
      .finally(() => {
        if (!controller.signal.aborted) loading.value = false
      })
  },
  { immediate: true },
)

function apply(selection: MemberSelection) {
  emit('change', selection)
}
</script>

<template>
  <div class="member-filter">
    <a-input
      v-model="query"
      allow-clear
      placeholder="搜索成员"
      aria-label="搜索成员"
      size="small"
    />
    <div class="member-actions">
      <a-button type="text" size="mini" @click="draft = all">全选</a-button>
      <a-button type="text" size="mini" @click="draft = { ...draft, exclude: !draft.exclude }">
        反选
      </a-button>
      <span>{{ draft.exclude ? '排除' : '已选' }} {{ draft.values.length }} 项</span>
    </div>
    <div class="member-list" :aria-busy="loading">
      <a-spin v-if="loading" />
      <span v-else-if="error" role="alert">{{ error }}</span>
      <template v-else>
        <div v-for="value in items" :key="JSON.stringify(value)" class="member-choice">
          <a-checkbox
            :aria-label="page ? '勾选 ' + memberLabel(value) : undefined"
            :model-value="selected(value)"
            :disabled="draft.values.length >= 500 && !draft.values.includes(value)"
            @change="draft = toggleMember(draft, value)"
          >
            <template v-if="!page">{{ memberLabel(value) }}</template>
          </a-checkbox>
          <a-button
            v-if="page"
            size="mini"
            type="text"
            title="仅选此成员"
            @click="apply({ exclude: false, values: [value] })"
          >
            {{ memberLabel(value) }}
          </a-button>
        </div>
        <span v-if="!items.length">无匹配成员</span>
      </template>
    </div>
    <div v-if="more || draft.values.length >= 500" class="member-note">
      {{ draft.values.length >= 500 ? '最多记录 500 项差异' : '搜索可查找更多成员' }}
    </div>
    <div class="member-footer">
      <a-button size="mini" @click="apply(all)">清除筛选</a-button>
      <a-button size="mini" type="primary" @click="apply(draft)">应用筛选</a-button>
    </div>
  </div>
</template>

<style scoped>
.member-choice {
  display: flex;
  align-items: center;
}
.member-actions,
.member-footer {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-block: 6px;
}
.member-actions span,
.member-note {
  color: var(--color-text-2);
  font-size: 12px;
}
.member-actions span {
  margin-inline-start: auto;
}
.member-footer {
  justify-content: flex-end;
  margin-bottom: 0;
}
.member-list {
  display: grid;
  justify-items: start;
  gap: 4px;
  max-height: min(168px, 22dvh);
  overflow: auto;
  padding-block: 6px;
  overflow-wrap: anywhere;
}
</style>
