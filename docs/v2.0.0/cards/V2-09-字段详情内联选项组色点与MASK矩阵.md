# V2-09 · 字段详情、内联选项组/色点与 MASK 矩阵

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-09` · `P1` · Phase 2 |
| **负责端 / 依赖** | 全栈 · 依赖 `V2-08` |
| **涉及模块** | `server/migrations/1073_*.sql`、`server/internal/security/contract.go`、`web/src/api/form.ts`、`web/src/modules/studio/FieldDrawer.vue` |

## 2. 需求背景与目标

v1.0.0 中 `SYS_COLUMN` 与 `SYS_LIMITVALUE` 分离维护，且缺少下拉色点、行着色及直观的 10 位 `sys_column.mask` 场景矩阵编辑界面。本卡在 Studio 字段详情抽屉内提供一站式配置，并与真实代码中的 MASK 判定完全对齐。

## 3. 数据库设计与迁移

- 新增迁移 `1073_v2_limitvalue_styles.sql`：
  - `sys_limitvalue` 增列：`color_token`（`text NOT NULL DEFAULT ''`）、`row_tint`（`text NOT NULL DEFAULT ''`）、`is_terminal_lock`（`char(1) NOT NULL DEFAULT 'N'`）。

## 4. 字段与选项动作详细逻辑

### 4.1 `内联维护选项组与选项值` 动作
1. **自动绑定或新建应用私有选项组**：若字段尚未关联 `sys_limitvalue_group_id`，点击“内联新增选项”时自动生成以 `<tableName>.<colName>` 命名且 **`subsystem_id = 当前应用`** 的 `sys_limitvalue_group`（按 `V2-01` 归属该应用独立发布），并回填至 `sys_column.sys_limitvalue_group_id`。若字段引用的是平台共享选项组（`subsystem_id IS NULL`），抽屉内只读展示并提示“共享选项组需在系统管理应用中修改，或一键克隆为本应用私有选项组”。
2. **选项行操作（增/改/排序/停用）**：
   - 校验同一选项组内 `value` 唯一；
   - 配置 `color_token`（用于列表/对象页色点徽章与看板标签）和 `row_tint`（列表整行背景着色，同表多字段配置行着色时按字段 `orderno` 升序取首个命中）；
   - 勾选 `is_terminal_lock='Y'` 标记终态锁定值。
3. **提交递增**：保存字段抽屉时同事务更新 `sys_column` 与 `sys_limitvalue`，并递增应用 `draft_revision`。

### 4.2 `终态锁（is_terminal_lock）` 运行态拦截逻辑
1. 读取记录时，若记录任意字段当前值命中 `is_terminal_lock='Y'`，前端对象页将该记录标记为终态只读（工具栏置灰 `保存` / `删除` 等普通写按钮，仅保留 `反提交` / `查看日志` 等允许动作）。
2. 服务端写入校验（`mutation_write.go`）：在事务内先读取当前记录旧值，若命中终态锁且当前动作非受控流转/反提交，直接拒绝修改并返回 `409 Conflict`（提示“记录已处于终态锁定状态”）。

### 4.3 `10 位 sys_column.mask 矩阵 + nullable + modifiable` 真实联动逻辑

严格对齐 `server/internal/security/contract.go:138-161`、`provider.go:238-244`、`listops/artifacts.go:293`、`app/print.go` 与 `web/src/api/form.ts:2-14`：

1. **10 位 `mask[0..9]`（对应 `MASK1..MASK10`）精确映射**：
   - `mask[0]`（`MASK1`）：**新增态（Create）对象页可见**
   - `mask[1]`（`MASK2`）：**新增态（Create）可写**
   - `mask[2]`（`MASK3`）：**查看/修改态（Object/Edit）对象页可见**
   - `mask[3]`（`MASK4`）：**修改态（Edit）可写**
   - `mask[4]`（`MASK5`）：**主列表列可见**
   - `mask[5]`（`MASK6`）：**关联子表页签列表列可见**
   - `mask[6]`（`MASK7`）：**列表打印（List Print）可见**
   - `mask[7]`（`MASK8`）：**列表导出 / 关联子表打印可见**
   - `mask[8]`（`MASK9`）：**单对象套打（Object Print）可见**
   - `mask[9]`（`MASK10`）：**扩展场景可见**
2. **独立属性与硬约束联动**：
   - **必填**：独立绑定 `sys_column.nullable`（`'N'` 必填 / `'Y'` 可空），**不占用 `mask` 位**；勾选必填且无 `defaultvalue` / 自动获取方式（`obtainmanner`）时，强制校验新增可写（`mask[0]=='1' && mask[1]=='1'`）。
   - **新增可写联动**：`CreateWritable` 要求 `mask[0]=='1' && mask[1]=='1'`；取消 `mask[0]` 时自动将 `mask[1]` 置 `'0'`；勾选 `mask[1]` 时自动将 `mask[0]` 置 `'1'`。
   - **修改可写联动**：`EditWritable` 要求 `modifiable=='Y' && mask[2]=='1' && mask[3]=='1'`；取消 `mask[2]` 时自动将 `mask[3]` 置 `'0'`；勾选 `mask[3]` 时自动将 `mask[2]` 置 `'1'` 且 `modifiable` 置 `'Y'`；关闭 `modifiable`（设为 `'N'`）时自动将 `mask[3]` 置 `'0'`。
   - **服务端归属列保护（`ServerOwned`）**：`id`、`sys_client_id`、`sys_org_id`（业务表）、`ownerid`、`modifierid`、`creationdate`、`modifieddate` 以及 `obtainmanner` 为 `trigger/operate/sysdate/pk` 的列，UI 强制锁定 `mask[1]='0'`、`mask[3]='0'`、`modifiable='N'`，防止配置出无效的可写掩码。

## 5. 验收标准与测试清单

- [ ] 在字段抽屉内联新增 `pm_project.stage` 选项并设置 `color_token` 与 `is_terminal_lock='Y'`，新选项组 `subsystem_id` 指向 `pm`，发布后列表渲染色点、终态记录前后端均拒绝普通修改（`409`）。
- [ ] 字段抽屉勾选的 10 位 `mask`、`nullable`、`modifiable` 与 `security.FieldAccess` / `web/src/api/form.ts` 在新增、修改、主列表、子表列表、导出、套打 6 类场景下的行为 100% 一致。
