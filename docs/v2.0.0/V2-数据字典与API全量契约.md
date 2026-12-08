# sky-xhsoft-bos v2.0.0 数据字典与 API 全量契约

> 本文档已逐项对照仓库真实代码（`server/migrations/1000_baseline.sql`、`1051_rename_product_xhsky.sql`、`1059_kanban_layouts.sql`、`server/internal/security/contract.go`、`server/internal/published/state_workflow.go`、`server/internal/managedaction/script.go`、`server/internal/catalog/http.go`、`web/src/api/form.ts`），精确定义 v2.0.0 的 **PostgreSQL 18.7 表字段**、**MASK 与工作流角色契约**、**REST API 路径** 与 **Goja 平台脚本 API**。

---

## 一、PostgreSQL 数据库迁移与表字段明细（`1070` ~ `1076`，保留系统号段 `190800–191499`）

### 1.1 `1070_v2_app_isolation.sql` · 应用隔离与 64 表归属（`V2-01`）

详见 [V2-P0应用独立发布技术方案](V2-P0应用独立发布技术方案.md)。

#### `public.sys_subsystem`（存量列 + v2 新增列）
- **存量列**：`id bigint`、`name text`、`orderno bigint`、`url text`、`iconurl text`、`comments text`、`customizeno text`、`ownerid text`、`modifierid text`、`creationdate text`、`modifieddate text`、`isactive text`、`pico text`、`mlink text`、`mdisp text`
- **v2.0.0 新增列**：

| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `app_key` | `text` | `NOT NULL UNIQUE` | 应用唯一英文键（存量回填：`#1 -> 'system'`、`#3 -> 'report'`、`#1000001 -> 'crm'`） |
| `app_type` | `text` | `NOT NULL DEFAULT 'business' CHECK (app_type IN ('system','business'))` | 应用类型 |
| `owner_id` | `bigint` | `NULL` | 应用负责人用户 ID |
| `table_prefix` | `text` | `NOT NULL DEFAULT ''` | 业务表命名前缀（如 `crm_`、`pm_`） |
| `draft_revision` | `bigint` | `NOT NULL DEFAULT 1` | 草稿修订号（每次修改应用草稿原子 +1） |
| `is_published` | `char(1)` | `NOT NULL DEFAULT 'N' CHECK (is_published IN ('Y','N'))` | 是否已在业务端发布可见（存量 3 个子系统回填 `'Y'`） |

#### `public.sys_table` 与可共享配置表归属列
| 表名 | 新增列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `sys_table` | `subsystem_id` | `bigint` | `NOT NULL REFERENCES public.sys_subsystem(id)` | 存量 81 张表按目录 → 父表 → 前缀确定性回填后加 `NOT NULL` |
| `sys_table` | `is_virtual` | `char(1)` | `NOT NULL DEFAULT 'N' CHECK (is_virtual IN ('Y','N'))` | 是否虚拟数据源表 |
| `sys_limitvalue_group` | `subsystem_id` | `bigint` | `NULL REFERENCES public.sys_subsystem(id)` | 非空为应用私有选项组；`NULL` 为平台共享词典（归 `system`） |
| `sys_portal` | `subsystem_id` | `bigint` | `NULL REFERENCES public.sys_subsystem(id)` | 应用专属门户归该应用；全局门户归 `system` |
| `sys_sequence` | `subsystem_id` | `bigint` | `NULL REFERENCES public.sys_subsystem(id)` | 应用专属序号器归该应用；全局序号器归 `system` |
| `re_print_template` | `subsystem_id` | `bigint` | `NULL REFERENCES public.sys_subsystem(id)` | 应用专属打印模板归该应用 |
| `re_v_cxtab_category` | `subsystem_id` | `bigint` | `NULL REFERENCES public.sys_subsystem(id)` | 报表分类归属（默认归 `report`） |

---

### 1.2 `1071_v2_publish_fingerprint.sql` · 发布指纹与 Diff 记录（`V2-02`）

#### `public.xhsky_meta_published`（存量列：`version`、`snapshot`、`published_at`、`published_by`、`publisher`、`change_summary`）
| 新增列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `app_key` | `text` | `NOT NULL DEFAULT 'all'` | 本次发布的目标应用键（单应用发布写具体 `app_key`，系统命令全量兼容写 `'all'`） |
| `app_revision` | `bigint` | `NOT NULL DEFAULT 0` | 发布时对应的 `sys_subsystem.draft_revision` |
| `candidate_fingerprint` | `text` | `NOT NULL DEFAULT ''` | 候选快照切片 + 授权草稿 SHA-256 指纹（用于 409 乐观锁） |
| `diff_summary_json` | `jsonb` | `NOT NULL DEFAULT '{}'::jsonb` | 按对象折叠的字段级 Diff 摘要 |
| `status` | `text` | `NOT NULL DEFAULT 'succeeded' CHECK (status IN ('succeeded','failed'))` | 发布结果状态 |
| `failure_reason` | `text` | `NOT NULL DEFAULT ''` | 失败记录原因（独立自治事务写入审计） |

---

### 1.3 `1072_v2_perm_draft.sql` · 授权草稿表（`V2-04`，严格对齐 `public.b_groupperm` 真实列名）

> **代码核对**：`public.b_groupperm` 经 `1051` 重命名及目录关系权限迁移后，真实列名为 `(group_id, sys_directory_id, permission, sqlfilter, fkfilters, filterdesc, relation_policy)`（见 `server/internal/catalog/permissions.go:137,231,239`）。

新建 `public.sys_groupperm_draft`：

| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `subsystem_id` | `bigint` | `NOT NULL REFERENCES public.sys_subsystem(id)` | 所属应用 ID（单应用发布同步边界） |
| `group_id` | `bigint` | `NOT NULL` | 权限组 ID（关联 `xhsky_group.id` / `sys_groups.id`） |
| `sys_directory_id` | `bigint` | `NOT NULL` | 目录 ID（**注意列名为 `sys_directory_id`**，与 `b_groupperm` 完全一致） |
| `permission` | `integer` | `NOT NULL CHECK (permission = 0 OR (permission BETWEEN 1 AND 31 AND permission % 2 = 1))` | 目录权限位组合（`Read=1`、`Write=3`、`Submit=5`、`Audit=9`、`Export=17`） |
| `sqlfilter` | `jsonb` | `NOT NULL DEFAULT '{"kind":"true"}'::jsonb` | 行级数据范围类型化 AST（`security.Scope` JSONB） |
| `fkfilters` | `jsonb` | `NOT NULL DEFAULT '[]'::jsonb` | 外键范围过滤数组 |
| `filterdesc` | `text` | `NOT NULL DEFAULT ''` | 范围条件可读文本描述 |
| `relation_policy` | `jsonb` | `NULL` | 目录关系权限策略（对齐 `catalog/permission_relations.go`） |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` | 草稿更新时间 |
| **主键** | — | `PRIMARY KEY (group_id, sys_directory_id)` | 首次迁移时从 `public.b_groupperm` 全量初始化 |

---

### 1.4 `1073_v2_limitvalue_styles.sql` · 选项色点、行着色与终态锁（`V2-09`）

#### `public.sys_limitvalue`（v2 新增列）
| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `color_token` | `text` | `NOT NULL DEFAULT ''` | 色点颜色令牌（`blue`/`green`/`amber`/`red`/`purple`/`gray`） |
| `row_tint` | `text` | `NOT NULL DEFAULT ''` | 列表整行背景着色令牌 |
| `is_terminal_lock` | `char(1)` | `NOT NULL DEFAULT 'N' CHECK (is_terminal_lock IN ('Y','N'))` | 命中该选项后是否锁定终态只读 |

---

### 1.5 `1074_v2_field_cascade.sql` · 字段级联过滤与自动带出（`V2-11`）

#### `public.sys_column`（v2 新增列）
| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `cascade_filter_expr` | `text` | `NOT NULL DEFAULT ''` | 受控 `@变量` 级联过滤表达式（如 `account_id = @ACCOUNT_ID`） |
| `auto_fill_mapping` | `jsonb` | `NOT NULL DEFAULT '{}'::jsonb` | 引用选中后自动带出赋值映射（`{"target_col":"ref_col.src_col"}`） |

---

### 1.6 `1075_v2_lifecycle_hooks.sql` · 7 阶段脚本钩子与动作参数（`V2-13`，号段 `191300–191399`）

#### `public.sys_table_hook`（新建，主键从 `1000000` 起自增，登记至 `meta.PublicationTables` 与 `packagebundle/model.go`）
| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `id` | `bigint` | `GENERATED BY DEFAULT AS IDENTITY (START WITH 1000000) PRIMARY KEY` | 主键 |
| `sys_table_id` | `bigint` | `NOT NULL REFERENCES public.sys_table(id) ON DELETE CASCADE` | 关联表单 |
| `hook_stage` | `text` | `NOT NULL CHECK (hook_stage IN ('init','before_save','ac','am','bd','submit','after_unsubmit'))` | 7 大生命周期阶段 |
| `exec_order` | `integer` | `NOT NULL DEFAULT 10` | 同阶段执行顺序 |
| `dirty_guard_fields` | `jsonb` | `NOT NULL DEFAULT '[]'::jsonb` | 字段变更守卫列表（空数组表示不限制） |
| `impl_type` | `text` | `NOT NULL CHECK (impl_type IN ('action_chain','script','extension_handler'))` | 实现方式（`action_chain` 编译为 `goja` 脚本执行） |
| `script_body` | `text` | `NOT NULL DEFAULT ''` | `goja` 脚本源码（≤ 50KB） |
| `handler_key` | `text` | `NOT NULL DEFAULT ''` | 扩展目录处理器键或动作链声明 JSON |
| `isactive` | `char(1)` | `NOT NULL DEFAULT 'Y'` | 是否启用 |

---

### 1.7 `1076_v2_kanban_layout.sql` · 通用看板布局（`V2-12`，号段 `191400–191499`）

> **红线说明**：历史表 `sys_view_layout` 已在 `1063_crm_custom_pages.sql` 中退役，且 `store/crm_custom_pages_upgrade_test.go:83` 显式断言 `sys_view_layout is null`，因此严禁使用 `sys_view_layout` 名称，统一新建 `public.sys_kanban_layout`。

| 列名 | PostgreSQL 类型 | 约束 / 默认值 | 说明 |
| --- | --- | --- | --- |
| `id` | `bigint` | `GENERATED BY DEFAULT AS IDENTITY (START WITH 1000000) PRIMARY KEY` | 主键 |
| `sys_table_id` | `bigint` | `NOT NULL REFERENCES public.sys_table(id) ON DELETE CASCADE` | 所属表单 |
| `layout_key` | `text` | `NOT NULL UNIQUE` | 布局唯一键（供 `table:<name>?layout=<key>` 引用） |
| `name` | `text` | `NOT NULL` | 看板名称 |
| `orderno` | `integer` | `NOT NULL DEFAULT 10` | 排序号 |
| `isactive` | `char(1)` | `NOT NULL DEFAULT 'Y' CHECK (isactive IN ('Y','N'))` | 是否启用 |
| `group_field_id` | `bigint` | `NOT NULL REFERENCES public.sys_column(id)` | 分列状态/阶段字段 |
| `title_field_id` | `bigint` | `NOT NULL REFERENCES public.sys_column(id)` | 卡片主标题字段 |
| `subtitle_field_id` / `amount_field_id` / `date_field_id` / `owner_field_id` / `weight_field_id` | `bigint` | `NULL` | 卡片副标题、金额汇总、日期、负责人、权重字段 |
| `default_period` | `text` | `NOT NULL DEFAULT '' CHECK (default_period IN ('','month','last','quarter','year'))` | 默认期间过滤 |

---

## 二、标准列、MASK 编码与审批角色真实规范

### 2.1 新建表单默认生成的 9 个标准物理列（`V2-08`）
| 物理列名 | 类型 | 可空 | 说明 |
| --- | --- | --- | --- |
| `id` | `bigint` | `NOT NULL` | 主键（`ServerOwned`，客户端不可写） |
| `sys_client_id` | `bigint` | `NOT NULL` | 所属租户/公司（`ServerOwned`） |
| `sys_org_id` | `bigint` | `NOT NULL` | 所属组织/部门（业务表 `ServerOwned`） |
| `name` | `text` | `NOT NULL` | 默认显示名（`isdk='Y'`） |
| `ownerid` | `bigint` | `NULL` | 创建人/负责人（`ServerOwned`） |
| `modifierid` | `bigint` | `NULL` | 最后修改人（`ServerOwned`） |
| `creationdate` | `timestamptz` | `NOT NULL DEFAULT now()` | 创建时间（`ServerOwned`） |
| `modifieddate` | `timestamptz` | `NOT NULL DEFAULT now()` | 修改时间（`ServerOwned`） |
| `isactive` | `char(1)` | `NOT NULL DEFAULT 'Y'` | 有效标志（`Y`/`N`） |

### 2.2 字段 10 位 `sys_column.mask` 与表字符 `sys_table.mask` 真实代码语义（`V2-09`）

> **代码来源**：`server/internal/security/contract.go:56-78,138-161`、`server/internal/security/provider.go:238-244`、`server/internal/listops/artifacts.go:293`、`server/internal/app/print.go:92`、`web/src/api/form.ts:2-14`。

1. **`sys_column.mask`（长度固定 10 的 `'0'/'1'` 字符串，0-indexed `mask[0..9]` 对应历史 `MASK1..MASK10`）**：

| 下标 (`scene`) | 历史名 | 真实代码作用 | 代码判定位置 |
| --- | --- | --- | --- |
| `mask[0]` | `MASK1` | **新增态（Create）对象页可见** | `form.ts: visible(field, true)`、`contract.go: CreateWritable` |
| `mask[1]` | `MASK2` | **新增态（Create）可写**（须同时 `mask[0]=='1'` 且非 `ServerOwned`） | `form.ts: editable(field, true)`、`contract.go:158` |
| `mask[2]` | `MASK3` | **查看/修改态（Object/Edit）对象页可见** | `form.ts: visible(field, false)`、`contract.go: EditWritable` |
| `mask[3]` | `MASK4` | **修改态（Edit）可写**（须同时 `mask[2]=='1'`、`modifiable=='Y'` 且非 `ServerOwned`） | `form.ts: editable(field, false)`、`contract.go:159` |
| `mask[4]` | `MASK5` | **主列表（List）列可见** | `form.ts: listVisible(field, false)` |
| `mask[5]` | `MASK6` | **关联子表页签列表（RefBy Child List）列可见** | `form.ts: listVisible(field, true)` |
| `mask[6]` | `MASK7` | **列表打印（List Print）可见** | `print.go: Scene 6`（`MASK7`） |
| `mask[7]` | `MASK8` | **列表导出 / 关联子表打印（Export / Subreport）可见** | `listops/artifacts.go: Scene 7`（`MASK8`） |
| `mask[8]` | `MASK9` | **单对象套打 / 子表查询（Object Print）可见** | `print_children.go: Scene 8`（`MASK9`） |
| `mask[9]` | `MASK10` | **扩展视图/保留场景可见** | `provider.go:242` |

- **必填不在 `mask` 中**：字段必填由 `sys_column.nullable`（`'N'` 必填 / `'Y'` 可空）控制；是否允许修改由 `sys_column.modifiable`（`'Y'`/`'N'`）与 `mask[2..3]` 共同控制。
- **表级操作掩码 `sys_table.mask`**（字符集合）：`Q`（查询与导出）、`A`（新增）、`M`（修改/分配/认领/转授）、`D`（删除）、`V`（作废）、`S`（提交）、`G`（批量提交）、`P` 或 `U`（反提交）。

### 2.3 审批工作流 7 个运行角色与“自动补齐 6 列”规范（`V2-15`）

> **代码来源**：`server/internal/published/state_workflow.go:130-158`（`validateWorkflowRoles` 与 `writableRoleColumns`）及 `server/internal/workflow/binding.go:23`。

启用审批的表必须在 `sys_workflow_binding.roles` 中完整映射 **7 个运行角色**（且均不可为生成列/标识列，不可同时作为 `sys_field_calc` 计算目标）。因标准表已具备 `isactive`，Studio“启用审批自动补列”向导实际幂等补齐其余 **6 个物理列**：

| 角色键 (`role`) | 默认物理列名 | PostgreSQL 类型与约束 | 校验要求（`writableRoleColumns`） |
| --- | --- | --- | --- |
| `status` | `status` | `bigint NOT NULL DEFAULT 1` | 数值型（`1`=草稿、`2`=已提交） |
| `au_state` | `au_state` | `text NULL` | 文本型，**必须允许 `NULL`** |
| `au_pi_id` | `au_pi_id` | `bigint NULL` | 数值型，**必须允许 `NULL`**（当前阶段实例 ID） |
| `round_no` | `round_no` | `bigint NOT NULL DEFAULT 0` | 数值型（审批轮次） |
| `execution_id` | `execution_id` | `bigint NULL` | 数值型，**必须允许 `NULL`** |
| `version` | `version` | `bigint NOT NULL DEFAULT 1` | 数值型（并发乐观锁版本） |
| `isactive` | `isactive` | `char(1) NOT NULL DEFAULT 'Y'` | 文本型（9 个标准列已自带，直接映射） |

---

## 三、REST API 路由契约（区分 v1.0.0 既有路由与 v2.0.0 新增路由）

### 3.1 直接复用的 v1.0.0 既有运行态与管理路由
| 既有路径 | 代码位置 | 用途 |
| --- | --- | --- |
| `GET /api/b/actions/{table}` | `catalog/actions.go:707` | 读取表单可用动作定义列表 |
| `POST /api/b/actions/{table}/{id}/execute` | `catalog/actions.go:724` | **执行表单动作**（含脚本动作、UI 动作、系统动作） |
| `POST /api/d/actions` · `POST /api/d/actions/batch` | `app/workflow_runtime.go:16,30` | 执行工作流审批/批量审批动作 |
| `GET /api/forms/{id}/table-sql` · `POST /api/forms/{id}/table-sql/{op}` | `app/app.go:79-80` | 单表 DDL 预览、保存点执行与菜单显示诊断 |
| `GET /api/b/groups/{id}/permissions` · `PUT /api/b/groups/{id}/permissions` | `catalog/http.go:82,93` | 存量实时权限矩阵读写（v2 Studio 新增 `?mode=draft` 或走下方 Studio 授权草稿接口） |
| `GET /api/b/packages` · `POST /api/b/packages/{operation}` | `app/catalog.go:29-30` | 存量配置包清单接口 |
| `POST /api/b/publish` | `catalog/runtime.go:260` | 系统命令 `RELOAD_SCHEMA` 全量兼容发布入口 |

### 3.2 v2.0.0 新增 Studio 专用路由（统一挂载于 `/api/studio/...`，复用 `App.route` 会话与 CSRF）
| 方法与路径 | 任务卡 | 核心请求体 / 参数 | 核心响应与错误码 |
| --- | --- | --- | --- |
| `GET /api/studio/apps` | `V2-07` | — | `200`: 应用卡片列表（含 `draft_revision`、`pending_count`、`is_published`） |
| `POST /api/studio/apps` | `V2-07` | `{ name, app_key, table_prefix, app_type, owner_id }` | `201`: 新建应用；`409`: `app_key` 或前缀冲突 |
| `GET /api/studio/apps/{appKey}/checklist` | `V2-07` | — | `200`: 6 步上线清单实时状态与跳转目标 |
| `POST /api/studio/apps/{appKey}/forms` | `V2-08` | `{ source_mode, name, aliasname, source_table?, is_tree?, is_virtual? }` | `201`: 生成 9 标准列、默认视图及 `sys_groupperm_draft` 草稿 |
| `GET /api/studio/apps/{appKey}/forms/{table}/validate` | `V2-08` | — | `200`: `{ valid, blocking:[], warnings:[] }` |
| `GET /api/studio/apps/{appKey}/permissions` · `PUT` | `V2-04` | `{ group_id, grants:[{sys_directory_id, permission, sqlfilter, fkfilters, relation_policy}] }` | `200`: 读写 `sys_groupperm_draft` 并递增 `draft_revision` |
| `POST /api/studio/apps/{appKey}/simulate-permission` | `V2-04` | `{ group_id, table, object_id?, use_draft }` | `200`: `{ menu_visible, permission, compiled_where, fields, actions }` |
| `GET /api/studio/apps/{appKey}/preflight` | `V2-03` | — | `200`: `{ passed:[], pending_ddl:[{table, ddl_sql}], blocking:[] }`（只读零写入） |
| `POST /api/studio/apps/{appKey}/apply-ddl` | `V2-03` | `{ expected_revision, tables:[] }` | `200`: 执行并自动返回新 `preflight`；`403`: 非安全管理员；`409`: 修订冲突 |
| `GET /api/studio/apps/{appKey}/diff` | `V2-02` | — | `200`: `{ base_version, draft_revision, candidate_fingerprint, objects:[...] }` |
| `POST /api/studio/apps/{appKey}/publish` | `V2-02` | `{ expected_revision, candidate_fingerprint, comment }` | `200`: `{ published_version }`；`409`: 乐观锁冲突；`422`: 跨应用越界或校验阻塞 |
| `GET /api/studio/apps/{appKey}/export-package` | `V2-05` | — | `200`: `.pkg.json`（含 `sqlfilter`/`fkfilters`/`relation_policy` 稳定键改写） |
| `POST /api/studio/packages/preview-import` | `V2-05` | `multipart/form-data` (`.pkg.json`) | `200`: `{ conflicts:[], group_mappings_required:[] }` |
| `POST /api/studio/packages/import-draft` | `V2-05` | `{ package_id, conflict_policy, group_mappings }` | `200`: 仅写入草稿与 `sys_groupperm_draft` |
| `POST /api/studio/apps/{appKey}/debug-field-load` | `V2-11` | `{ table, column, context_vars }` | `200`: `{ parameterized_sql, params, matched_count, sample_rows }` |
| `POST /api/studio/apps/{appKey}/test-hook` | `V2-13` | `{ table, hook_stage, record, old_record }` | `200`: `SAVEPOINT` 强制回滚后的执行轨迹与日志 |
| `GET /api/studio/extensions/catalog` | `V2-14` | — | `200`: `{ ui_effects, jobs, frontend_views, approved_sps }` |
| `POST /api/studio/apps/{appKey}/forms/{table}/enable-workflow` | `V2-15` | — | `200`: 幂等补齐 6 列并生成 `sys_workflow_binding` 7 角色映射草稿 |
| `POST /api/studio/apps/{appKey}/workflows/{id}/simulate` | `V2-15` | `{ mock_record }` | `200`: `{ matched_process, nodes, assignees, skipped_reasons }` |
| `GET /api/studio/apps/{appKey}/preview-model` | `V2-16` | `?group_id=...` | `200`: 内存合成的“基线 + 当前应用草稿”多态预览模型 |

---

## 四、`goja` 平台脚本 API 清单（严格区分存量与新增）

保留沙箱配额（源码 ≤ 50KB、单次执行 API 调用 ≤ 2000 次、超时 10s、`api.query` 单次上限 `MaxBatchRows = 500`）：

1. **v1.0.0 已实现属性与方法（`server/internal/managedaction/script.go:343-462`）**：
   - 既有冻结属性与返回值导航：**`api.record`**（冻结 `Ref` 对象）、**`api.ids`**（冻结选中行 ID 数组）、`return { open: "..." }` 跳转
   - 参数与读取：`api.param(key)`、`api.get(tableOrRef, idOrKey)`、`api.field(row, key)`、`api.id(val)`、`api.select(table, filter)`、`api.find(table, filter)`、`api.query(table, spec)`
   - 数据写操作：`api.create(table, values)`、`api.update(table, id, patch)`、`api.remove(table, id)`
   - 中断回滚与工具函数：**`api.fail(message)`（已存在，抛出业务错误并回滚当前事务）**、`api.text(v)`、`api.number(v)`、`api.round(v, scale)`、`api.today()`
2. **v2.0.0 新增属性与方法（`V2-13` 扩展）**：
   - 上下文与改值：`api.setField(key, val)` / `api.patch(values)`（**仅 `BeforeSave` 阶段可用**，写入非 `Protected` 待保存字段，保持 `api.record` 冻结 `Ref` 兼容性）、`api.oldRecord`（修改前冻结 `Ref` 快照，新增时为 `null`）、`api.changed(field)`（判断字段值是否发生变更）、`api.actor()`（只读返回当前会话 `{ user_id, client_id, org_id }`，源自服务端 `security.Subject`）
   - 批量与主子表便捷接口：`api.children(subTable)`（读取当前主记录下关联子表行）、`api.batchUpdate(table, ids, patch)`（受 500 行上限与行级权限保护）、`api.notify(userIds, title, body)`（在事务成功提交后投递站内通知）

---

## 五、仓库强约束与 CI 自动化门禁清单（开发必读）

1. **系统保留 ID 号段与自增起点**：`1068_portal_blocks.sql` 已用到 `190700–190799`；v2.0.0 迁移 `1070`～`1076` 按每文件 100 个分配 **`190800–191499`**；所有新业务/配置表自增列统一使用 `GENERATED BY DEFAULT AS IDENTITY (START WITH 1000000)`。
2. **`server/migrations/metadata_policy.json` 门禁（`store/initialization_markers_test.go`）**：
   - 新建的不作为通用表单开放的内部表（如 `public.sys_groupperm_draft`）**必须同步加入 `metadata_policy.json` 的 `"tables"` 数组**；
   - 作为通用配置表开放的新表（如 `sys_table_hook`、`sys_kanban_layout`）必须在迁移中登记 `sys_table` / `sys_column`；修改存量系统表单字段属性须调用 `public.xhsky_upgrade_system_form(...)` 台账函数（参照 `1067`）。
3. **`server/internal/packagebundle/model.go` 白名单同步**：`1070`～`1076` 新增的所有可导出配置表与配置列必须同步登记到 `packagebundle/model.go`，否则配置包导出/校验会遗漏或报错；严禁复活已退役的 `sys_view_layout` / `sys_page` / `sys_home_widget`。
4. **Go 单行 160 字符门禁（`scripts/check_go_lines.py`）**：`make lint` 强制检查 `server/cmd` 与 `server/internal` 下所有 `.go` 文件每行 `<= 160` 字符，提交前必须通过 `make lint`、`bash scripts/go-test.sh` 与 `make test-web`。
