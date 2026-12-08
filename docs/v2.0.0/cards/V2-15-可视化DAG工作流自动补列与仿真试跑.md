# V2-15 · 可视化 DAG 工作流、自动补列与仿真试跑

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-15` · `P2` · Phase 3 |
| **负责端 / 依赖** | 全栈 · 依赖 `V2-08` |
| **涉及模块** | `server/internal/published/state_workflow.go`、`server/internal/workflow/`、`web/src/modules/studio/WorkflowDagEditor.vue` |

## 2. 需求背景与目标

v1.0.0 工作流内核（`au_process` / `au_phase` / `sys_workflow_binding`）已支持条件分支跳过与多轮审批运行时，但手工开启审批需要在业务表手工补齐运行角色列并手配 `sys_workflow_binding`，且缺少 DAG 可视化画布与只读仿真试跑。本卡严格对齐 `published/state_workflow.go:130-158` 真实校验契约，交付一键自动补列、DAG 画布与仿真器。

## 3. 核心功能与真实代码对齐

### 3.1 `启用审批自动补齐 6 列` 动作（凑齐 7 个 `WorkflowRoles`）
严格对齐 `validateWorkflowRoles` 与 `writableRoleColumns`（`server/internal/published/state_workflow.go:130-158`）：
1. 审批引擎要求 `sys_workflow_binding.roles` 必须完整映射 **7 个运行角色**：`status`、`au_state`、`au_pi_id`、`round_no`、`execution_id`、`version`、`isactive`。
2. 调用 `POST /api/studio/apps/{appKey}/forms/{table}/enable-workflow` 时，由于标准表单已具备 `isactive`（`char(1) DEFAULT 'Y'`），服务端在草稿中**幂等检查并补齐其余 6 个物理列定义**（若同名列已存在且类型合规直接复用，不重复插入）：
   - `status`：`bigint NOT NULL DEFAULT 1`（`1`=草稿、`2`=已提交，`MASK` 设为对象/列表只读不可手改）；
   - `au_state`：`text NULL`（审批状态结论，**物理列必须允许 `NULL`**，否则发布校验报错）；
   - `au_pi_id`：`bigint NULL`（当前阶段实例 ID，**物理列必须允许 `NULL`**）；
   - `round_no`：`bigint NOT NULL DEFAULT 0`（审批轮次）；
   - `execution_id`：`bigint NULL`（审批执行 ID，**物理列必须允许 `NULL`**）；
   - `version`：`bigint NOT NULL DEFAULT 1`（乐观锁并发版本列）。
3. **冲突保护**：校验上述 7 个角色列均非生成列/自增标识列、不与 `sys_state_model` 主状态字段同名，且均未作为 `sys_field_calc` 的计算目标列；自动在 `public.sys_workflow_binding` 写入或更新该表的 7 角色映射草稿，并递增应用 `draft_revision`（物理列随后由 `V2-03` 预检并执行 `ALTER TABLE` DDL 落库）。

### 3.2 `DAG 条件分支可视化画布`
- 基于现有 `au_process`、`au_phase`、`au_phase_user` 与阶段跳过条件模型，提供图形化节点画布：
  - 支持开始节点、条件分支（如 `amount >= 1000000` 走总监会签，否则自动跳过）、串行/会签（`permit_num`）节点、超时规则（`WAITTIME` + 超时动作）及阶段回调程序（无必填交互参数的本表 `managed` 脚本动作，见 `state_workflow.go:293-295`）。
- 保存画布时写入草稿表并递增所属应用的 `draft_revision`。

### 3.3 `只读仿真试跑 API`
- `POST /api/studio/apps/{appKey}/workflows/{id}/simulate`
- 输入模拟单据字段 JSON（如 `{"amount": 1200000, "dept_id": 10}`），在内存中运行流程匹配与各阶段条件求值、审批人解析（`au_phase_user`），返回：
  - 命中的 `au_process`、完整节点路径、各阶段解析出的有效审批人列表、被跳过节点及跳过原因，全程零数据库写入。

## 4. 验收标准与测试清单

- [ ] 对新建的 `pm_project` 调用 `enable-workflow` → 执行 `V2-03` 建表 DDL → 执行 `V2-02` 发布，`compileStateWorkflow`（含 `validateWorkflowRoles` 与 `writableRoleColumns`）一次通过零报错。
- [ ] 重复调用 `enable-workflow` 保持幂等，不产生重复字段或覆盖已有合规角色映射。
- [ ] 仿真试跑输入 `amount=1200000` 命中高额会签阶段；输入 `50000` 准确标记该阶段跳过及原因，业务表与 `au_phaseinstance` 零写入。
