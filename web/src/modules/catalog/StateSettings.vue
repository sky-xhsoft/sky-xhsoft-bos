<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../../api'
import { confirmDiscard } from '../../components/common/discard'

const props = defineProps<{ id: number }>()
const tabs = { model: '状态模型', transitions: '流转', locks: '锁定', workflow: '审批映射' }
type Kind = keyof typeof tabs
const sectionHelp: Record<Kind, string> = {
  model: '选择记录的状态字段。状态值可以在这里定义，也可以从引用字典读取。',
  transitions:
    '配置记录从哪个状态流转到哪个状态，以及触发方式和执行条件。手动流转可在业务对象上显示为操作。',
  locks: '配置记录进入指定状态后，哪些字段或明细操作受限。',
  workflow: '把运行状态与审批结果映射到表单字段。审批步骤与审核人员在工作流模板中维护。',
}
const roles = {
  status: '运行状态',
  au_state: '审批结论',
  au_pi_id: '阶段实例',
  round_no: '轮次',
  execution_id: '业务执行 ID',
  version: '版本',
  isactive: '启用',
}
interface Definition {
  dictionary?: { code: string; sort: string; terminal: string }
  field?: string
  states?: { value: string; sort: number; terminal: boolean }[]
  source?: string
  target?: string
  condition?: string
  confirmation?: string
  event?: string
  role_id?: number
  action_id?: number
  state?: string
  child?: string
  operation?: string
  roles?: Record<string, string>
  managed_submit?: boolean
  programs?: { key: string; action_id: number; result: string }[]
}
interface Draft {
  id: number
  version: string
  code?: string
  definition: Definition
}
const kind = ref<Kind>('model')
const open = ref(false)
const busy = ref(false)
const drafts = ref<Draft[]>([])
const edit = ref<Draft>()
const error = ref('')
let editBaseline = ''
function selectSection(next: Kind) {
  if (next === kind.value && !error.value) return
  confirmDiscard(!!edit.value && JSON.stringify(edit.value) !== editBaseline, () => void load(next))
}
function description(draft: Draft) {
  const { field, dictionary, states, source, target, event, state, child, roles, action_id } =
    draft.definition
  switch (kind.value) {
    case 'model':
      return [field, dictionary ? '引用字典' : `固定状态（${states?.length ?? 0} 项）`]
        .filter(Boolean)
        .join(' · ')
    case 'transitions':
      return [
        source && target ? `${source} → ${target}` : '',
        event || '手动',
        action_id ? `受管动作 #${action_id}` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    case 'locks':
      return [state, child || '主表', field].filter(Boolean).join(' · ')
    case 'workflow':
      return Object.entries(roles ?? {}).filter(([, value]) => value).length + ' 项字段映射'
  }
}
const path = () => `/forms/${props.id}/state/${kind.value}`
async function load(k: Kind) {
  open.value = true
  kind.value = k
  edit.value = undefined
  drafts.value = []
  busy.value = true
  error.value = ''
  try {
    drafts.value = await api<Draft[]>(path())
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function begin(d?: Draft) {
  const definition =
    kind.value === 'model'
      ? { states: [{ value: '', sort: 10, terminal: false }] }
      : kind.value === 'workflow'
        ? {
            roles: Object.fromEntries(
              Object.keys(roles).map((k) => [k, k.startsWith('au_') ? '' : k]),
            ),
          }
        : kind.value === 'locks'
          ? { operation: 'update' }
          : {}
  edit.value = d ? JSON.parse(JSON.stringify(d)) : { id: 0, version: '', definition }
  editBaseline = JSON.stringify(edit.value)
}
function toggleDictionary() {
  const d = edit.value!.definition
  if (d.dictionary) {
    delete d.dictionary
    d.states = []
  } else {
    delete d.states
    d.dictionary = { code: 'code', sort: 'sort_no', terminal: 'terminal_flag' }
  }
}
async function save(method: 'PUT' | 'DELETE') {
  busy.value = true
  error.value = ''
  try {
    const draft = edit.value!
    const definition = { ...draft.definition }
    if (!definition.role_id) delete definition.role_id
    if (!definition.action_id) delete definition.action_id
    await api(path(), method, { ...draft, definition })
    await load(kind.value)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section aria-label="状态与审批">
    <button v-if="!open" type="button" @click="load('model')">状态与审批</button>
    <fieldset v-else :disabled="busy">
      <legend>状态与审批</legend>
      <button
        v-for="(label, k) in tabs"
        :key="k"
        type="button"
        :aria-pressed="kind === k"
        @click="selectSection(k)"
      >
        {{ label }}
      </button>
      <p>{{ sectionHelp[kind] }}</p>
      <p>修改保存为草稿，发布后生效。</p>
      <template v-if="!edit">
        <ul v-if="drafts.length">
          <li v-for="d in drafts" :key="d.id">
            <button type="button" @click="begin(d)">{{ d.code || tabs[kind] }}</button>
            <span v-if="description(d)">{{ description(d) }}</span>
          </li>
        </ul>
        <p v-else-if="!error">暂无{{ tabs[kind] }}</p>
        <button
          v-if="!drafts.length || kind === 'transitions' || kind === 'locks'"
          type="button"
          @click="begin()"
        >
          新增{{ tabs[kind] }}
        </button>
      </template>
      <template v-else>
        <label v-if="kind === 'transitions' || kind === 'locks'">
          编码
          <input v-model="edit.code" />
        </label>
        <template v-if="kind === 'model'">
          <label>
            状态字段
            <input v-model="edit.definition.field" />
          </label>
          <label>
            <input
              type="checkbox"
              :checked="!!edit.definition.dictionary"
              @change="toggleDictionary"
            />
            使用引用字典
          </label>
          <template v-if="edit.definition.dictionary">
            <label>
              字典编码字段
              <input v-model="edit.definition.dictionary.code" />
            </label>
            <label>
              字典顺序字段
              <input v-model="edit.definition.dictionary.sort" />
            </label>
            <label>
              字典终态字段
              <input v-model="edit.definition.dictionary.terminal" />
            </label>
          </template>
          <div v-for="(s, i) in edit.definition.states" :key="i">
            <label>
              状态值
              <input v-model="s.value" />
            </label>
            <label>
              排序
              <input v-model.number="s.sort" type="number" />
            </label>
            <label>
              <input v-model="s.terminal" type="checkbox" />
              终态
            </label>
            <button type="button" @click="edit.definition.states!.splice(i, 1)">移除状态</button>
          </div>
          <button
            v-if="!edit.definition.dictionary"
            type="button"
            @click="
              edit.definition.states!.push({
                value: '',
                sort: 10 * (edit.definition.states!.length + 1),
                terminal: false,
              })
            "
          >
            添加状态
          </button>
        </template>
        <template v-if="kind === 'transitions'">
          <label>
            源状态
            <input v-model="edit.definition.source" />
          </label>
          <label>
            目标状态
            <input v-model="edit.definition.target" />
          </label>
          <label>
            条件表达式
            <input v-model="edit.definition.condition" />
          </label>
          <label>
            执行权限组 ID
            <input v-model.number="edit.definition.role_id" type="number" min="0" />
          </label>
          <label>
            确认提示
            <input v-model="edit.definition.confirmation" />
          </label>
          <label>
            受管动作 ID
            <input v-model.number="edit.definition.action_id" type="number" min="0" />
          </label>
          <label>
            触发方式
            <select v-model="edit.definition.event">
              <option value="">手动</option>
              <option value="pending">进入待审</option>
              <option value="approve">通过并执行成功</option>
              <option value="reject">驳回</option>
              <option value="withdraw">撤回</option>
              <option value="unsubmit">取消提交</option>
            </select>
          </label>
        </template>
        <template v-if="kind === 'locks'">
          <label>
            锁定状态
            <input v-model="edit.definition.state" />
          </label>
          <label>
            明细表（单头留空）
            <input v-model="edit.definition.child" />
          </label>
          <label>
            锁定字段或明细外键
            <input v-model="edit.definition.field" />
          </label>
          <label>
            操作
            <select v-model="edit.definition.operation">
              <option value="update">修改</option>
              <option value="insert">新增明细</option>
              <option value="delete">删除</option>
            </select>
          </label>
        </template>
        <template v-if="kind === 'workflow' && edit.definition.roles">
          <label v-for="(label, role) in roles" :key="role">
            {{ label }}字段
            <input v-model="edit.definition.roles[role]" />
          </label>
          <label>
            <input v-model="edit.definition.managed_submit" type="checkbox" />
            使用校验规则及受管动作接管旧提交、检查与取消提交程序
          </label>
          <div v-for="(program, index) in edit.definition.programs" :key="index">
            <label>
              阶段程序编码
              <input v-model="program.key" />
            </label>
            <label>
              受管动作 ID
              <input v-model.number="program.action_id" type="number" min="1" />
            </label>
            <label>
              成功后结论
              <select v-model="program.result">
                <option value="W">待批</option>
                <option value="A">批准</option>
                <option value="R">驳回</option>
              </select>
            </label>
            <button type="button" @click="edit.definition.programs!.splice(index, 1)">
              移除阶段程序
            </button>
          </div>
          <button
            type="button"
            @click="(edit.definition.programs ??= []).push({ key: '', action_id: 0, result: 'W' })"
          >
            添加阶段程序
          </button>
        </template>
        <button type="button" class="config-primary" @click="save('PUT')">保存草稿</button>
        <button v-if="edit.id" type="button" @click="save('DELETE')">删除草稿</button>
        <button
          type="button"
          @click="
            confirmDiscard(JSON.stringify(edit) !== editBaseline, () => {
              edit = undefined
            })
          "
        >
          取消
        </button>
      </template>
      <p v-if="error" role="alert">{{ error }}</p>
    </fieldset>
  </section>
</template>
