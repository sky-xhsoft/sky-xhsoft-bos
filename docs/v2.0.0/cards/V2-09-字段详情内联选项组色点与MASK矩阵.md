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
  - `sys_limitvalue` 增列：`color_token`（`text NOT NULL DEFAULT ''`）、`row_tint`（`text NOT NULL DEFAULT ''`）、`is_terminal_lock`（`char(1) NOT NULL DEFAULT 'N'`）。

## 4. 字段与选项动作详细逻辑

### 4.1 `内联维护选项组与选项值` 动作
1. **自动绑定或新建选项组**：若字段尚未关联 `sys_limitvalue_group_id`，点击“内联新增选项”时自动生成以 `<tableName>.<colName>` 命名的 `sys_limitvalue_group` 并回填至 `sys_column.sys_limitvalue_group_id`。
2. **选项行操作（增/改/排序/停用）**：
   - 校验同一选项组内 `value` 唯一；
   - 配置 `color_token`（用于列表/对象页色点徽章与看板标签）和 `row_tint`（列表行高亮，同表多个字段配置行着色时按字段 `orderno` 优先级取首个命中）；
   - 勾选 `is_terminal_lock='Y'` 标记终态值。
3. **提交递增**：保存字段抽屉时同事务更新 `sys_column` 与 `sys_limitvalue`，并递增应用 `draft_revision`。

### 4.2 `终态锁（is_terminal_lock）` 运行态拦截逻辑
1. 读取记录时，若记录任意字段命中 `is_terminal_lock='Y'` 的选项值，前端对象页将该记录标记为终态只读（工具栏禁用 `保存` / `删除` 等写操作按钮，仅保留 `反提交` / `查看日志` 等允许动作）。
2. 服务端写入校验（`mutation_write.go`）：在事务内先读取当前记录旧值，若命中终态锁且当前动作未显式声明“允许解锁/反提交”，直接拒绝修改并返回 `409 Conflict`（提示“记录已处于终态锁定状态”）。

### 4.3 `10 位 MASK 矩阵与字段安全等级` 联动逻辑
1. 10 位 MASK 掩码按位 `[0..9]` 映射：`[0] 列表可见`、`[1] 查询条件`、`[2] 对象可见`、`[3] 新增可填`、`[4] 修改可编辑`、`[5] 必填`、`[6] 导出可见`、`[7] 导入可写`、`[8] 批量修改`、`[9] 复制携带`。
2. **约束联动**：取消 `[2] 对象可见` 时自动取消 `[3]`、`[4]`、`[5]`；勾选 `[5] 必填` 时自动确保 `[2]`、`[3]` 或 `[4]` 至少开启其一；保护列（`id` / `creationdate` / `modifieddate` 等）禁止开启 `[3]`/`[4]`/`[7]`/`[8]`。

## 5. 验收标准与测试清单

- [ ] 在字段抽屉内联新增 `pm_project.status` 选项并设置 `color_token` 与 `is_terminal_lock='Y'`，发布后列表渲染色点、终态记录前后端均禁止直接修改。
- [ ] MASK 矩阵联动校验与 10 位编码双向同步无误差。
