# V2-15 · 可视化 DAG 工作流、自动补列与仿真试跑

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-15` · `P2` · Phase 3 |
| **负责端 / 依赖** | 全栈 · 依赖 `V2-08` |
| **涉及模块** | `server/internal/workflow/`、`web/src/modules/studio/WorkflowDagEditor.vue` |

## 2. 需求背景与目标

v1.0.0 `au_process` / `au_phase` 已支持条件跳过与审批运行时，但缺乏自动补全审批字段向导、DAG 可视化编排及上线前仿真试跑。

## 3. 核心功能

1. **启用审批自动补列**：`POST /api/studio/apps/{appKey}/forms/{table}/enable-workflow`
   - 自动检查并补充 6 个标准审批列（`au_state`、`au_process_id`、`au_pi_id`、`submitter_id`、`submit_time`、`au_comments`）至草稿字段，后续通过 `V2-03` 建表。
2. **DAG 条件分支画布**：可视化配置开始节点、条件分支（如 `amount >= 1000000`）、串行/会签审批节点、超时提醒与驳回路径。
3. **只读仿真试跑 API**：`POST /api/studio/apps/{appKey}/workflows/{id}/simulate`
   - 输入模拟单据字段 JSON，返回命中流程、经过节点、解析出的审批人列表及条件跳过原因（零数据库写入）。

## 4. 验收标准与测试清单

- [ ] 仿真试跑输入 `budget=1200000` 命中“总监加签”节点；输入 `50000` 正确返回该节点被跳过及原因。
- [ ] 一键补全 6 审批字段无重复报错，可重复幂等执行。
