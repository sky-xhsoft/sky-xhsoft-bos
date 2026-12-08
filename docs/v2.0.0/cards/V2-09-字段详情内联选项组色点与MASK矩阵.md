# V2-09 · 字段详情、内联选项组/色点与 MASK 矩阵

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-09` · `P1` · Phase 2 |
| **负责端 / 依赖** | 全栈 · 依赖 `V2-08` |
| **涉及模块** | `server/migrations/1073_*.sql`、`server/internal/meta`、`web/src/modules/studio/FieldDrawer.vue` |

## 2. 需求背景与目标

v1.0.0 中 `SYS_COLUMN` 与 `SYS_LIMITVALUE` 分离维护，且缺少下拉色点、行着色及直观的 10 位 MASK 权限矩阵编辑界面。本卡在 Studio 字段详情抽屉内提供一站式配置。

## 3. 数据库设计与迁移

- 新增迁移 `1073_v2_limitvalue_styles.sql`：
  - `sys_limitvalue` 增列：`color_token`（色点标识，如 `blue/green/amber/red/purple/gray`）、`row_tint`（整行着色开关/背景色令牌）、`is_terminal_lock`（终态锁标志，配合状态机使用）。

## 4. 前端与运行态规范

1. **5 种下拉控件统一配置**：普通单选下拉、多选标签下拉、色点状态下拉、树形/引用下拉、级联过滤下拉。
2. **内联选项组编辑**：在字段详情抽屉中直接增删改 `sys_limitvalue` 选项值、排序号、色点颜色、行着色与终态锁，保存时同事务递增应用 `draft_revision`。
3. **10 位 MASK 矩阵与字段访问级别**：可视化勾选列表可见/可查/对象可见/可新增/可修改/必填/导入/导出等 MASK 位及字段安全等级。
4. **运行态渲染**：`DataTable.vue` 与 `FieldControl.vue` 读取已发布元模型中的 `color_token` 与 `row_tint`，自动渲染色点徽章与列表行高亮。

## 5. 验收标准与测试清单

- [ ] 在字段详情中内联新增 `pm_project.status` 选项并配置色点与终态锁，发布后列表与对象页立即渲染色点。
- [ ] MASK 矩阵勾选与 `sys_column.mask` 编码双向一致，无位偏移错误。
