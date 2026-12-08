# V2-03 · 发布前只读预检与多表建表 DDL 复检

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-03` · `P0` · Phase 1 |
| **负责端 / 依赖** | 全栈 · 依赖 `V2-01`、`V2-02` |
| **涉及模块** | `server/internal/app/form_sql.go`、`server/internal/published`、`web/src/modules/studio` |

## 2. 需求背景与目标

打通“发布前只读预检”与“多表 PostgreSQL 建表 DDL 执行”，确保元数据与物理表结构一致，且预检过程绝对无副作用。

## 3. 后端 API 契约

1. `GET /api/studio/apps/{appKey}/preflight`（只读、零写入）
   - 检查全部元数据静态规则（PK/DK/引用目标/公式语法/动作绑定）及 `information_schema.tables` / `columns` 物理表差异；
   - 返回三态分组：`passed`（通过）、`pending_ddl`（待建表/待增列，附带生成好的 **PostgreSQL 18.7 DDL**）、`blocking`（阻塞错误，含定位链接）。
2. `POST /api/studio/apps/{appKey}/apply-ddl`
   - 仅限安全管理员（`b_security_admin`）调用；
   - 携带 `expected_revision`，在保存点事务内按依赖顺序执行多表建表/增列 DDL；
   - **失败回滚**：任意一条 DDL 报错立即全量回滚，返回详细 SQL 错误；成功后自动在同修订下返回最新 `preflight` 复检结果。

## 4. 前端规范

- Studio 发布前检查抽屉/工作台：三态徽章统计 + 暗色只读 PostgreSQL DDL 代码块（支持复制与一键执行建表）+ 执行后自动复检。
- **严禁生成 Oracle 类型**（如 `NUMBER` / `VARCHAR2`），统一映射 PostgreSQL 类型（`BIGINT` / `NUMERIC` / `VARCHAR` / `TIMESTAMPTZ` / `JSONB`）。

## 5. 验收标准与测试清单

- [ ] **预检无副作用**：多次调用 `preflight` 不改变 `draft_revision` 与物理表结构。
- [ ] **DDL 回滚**：构造第 2 张表非法列名，执行 `apply-ddl` 后第 1 张表同样被回滚。
- [ ] **复检闭环**：新建 `pm_project` + `pm_task` 两张草稿表后执行 `apply-ddl`，复检状态由 `pending_ddl` 变为 `passed`。
