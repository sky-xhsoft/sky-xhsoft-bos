<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Field } from '../../api'
import { confirmDiscard } from '../../components/common/discard'
import ScopeEditor, { type Scope } from './ScopeEditor.vue'
import RelationPolicyEditor, { type RelationPolicy } from './RelationPolicyEditor.vue'
import { scopeText, type Grant } from './usePermissionDraft'

const props = defineProps<{ row: Grant; fields: Field[] }>()
const emit = defineEmits<{
  cancel: []
  confirm: [scope: Scope, description: string, policy: RelationPolicy]
}>()
const draft = ref<Scope>(JSON.parse(JSON.stringify(props.row.scope)))
const policy = ref<RelationPolicy>(
  JSON.parse(JSON.stringify(props.row.relation_policy ?? { enabled: false })),
)
const description = ref(props.row.filterdesc)
const labels = computed(() => Object.fromEntries(props.fields.map((f) => [f.key, f.label])))
const dirty = computed(
  () =>
    JSON.stringify(draft.value) !== JSON.stringify(props.row.scope) ||
    description.value !== props.row.filterdesc ||
    JSON.stringify(policy.value) !==
      JSON.stringify(props.row.relation_policy ?? { enabled: false }),
)
function cancel() {
  confirmDiscard(dirty.value, () => emit('cancel'))
}
</script>
<template>
  <aside class="b-scope-panel" aria-label="范围过滤">
    <header>
      <div>
        <strong>范围过滤</strong>
        <div class="b-scope-sub">{{ row.label }} · {{ row.table }}</div>
      </div>
      <a-button type="text" aria-label="关闭范围过滤" @click="cancel">关闭</a-button>
    </header>
    <div class="b-scope-body">
      <a-form :model="{ description }" layout="vertical">
        <a-form-item label="范围说明（显示在权限表中）">
          <a-input v-model="description" :input-attrs="{ 'aria-label': '范围说明' }" />
        </a-form-item>
      </a-form>
      <ScopeEditor v-model="draft" :fields="fields" />
      <p class="b-scope-note">
        可选：固定值、当前用户、当前客户、当前组织。数字字段还可选择“当前组织及下级”。比较方式“为空
        / 非空”不需要取值。
      </p>
      <RelationPolicyEditor v-if="row.table" v-model="policy" :table="row.table" :fields="fields" />
      <div class="b-scope-effect" aria-label="生效条件">
        <strong>生效条件</strong>
        <div>{{ scopeText(draft, labels) }}</div>
      </div>
      <p v-if="row.fkfilters?.length" class="b-scope-note">
        另有 {{ row.fkfilters.length }} 条关联范围条件（来自原版配置），保存时保持不变。
      </p>
    </div>
    <footer>
      <span class="b-scope-note">确定后计入本次修改，点“提交”才生效。</span>
      <a-button @click="cancel">取消</a-button>
      <a-button type="primary" @click="emit('confirm', draft, description, policy)">确定</a-button>
    </footer>
  </aside>
</template>
<style scoped>
.b-scope-panel {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  width: min(440px, 100%);
  z-index: 3;
  display: flex;
  flex-direction: column;
  background: var(--color-bg-2);
  border-left: 1px solid var(--color-border-2);
  box-shadow: -4px 0 12px rgb(0 0 0 / 10%);
}
header,
footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: var(--density-gap);
}
header {
  border-bottom: 1px solid var(--color-border-2);
}
footer {
  border-top: 1px solid var(--color-border-2);
}
.b-scope-sub,
.b-scope-note {
  color: var(--color-text-3);
}
.b-scope-body {
  flex: 1;
  overflow: auto;
  padding: var(--density-gap);
}
.b-scope-effect {
  background: var(--color-primary-light-1);
  padding: var(--density-gap);
  margin: var(--density-gap) 0;
}
@media (max-width: 900px) {
  .b-scope-panel {
    width: 100%;
  }
}
</style>
