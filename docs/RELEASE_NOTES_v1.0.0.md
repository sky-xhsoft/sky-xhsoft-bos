# sky-xhsoft-bos v1.0.0 发布说明

**发布版本**：`v1.0.0`  
**发布日期**：2026-12-08  
**代码基线**：`main`（合并自 `recovery/disk-20261201` 整理提交）

---

## 一、版本范围与核心能力

sky-xhsoft-bos v1.0.0 是基于元数据驱动重构的业务平台首个正式基线版本，包含服务端单二进制 `xh-sky`（`api` / `worker` / `web` / `install` / `migrate` / `publish`）与 Vue 3 前端：

1. **元数据与发布内核**
   - 草稿（`public`）与运行投影（`xhsky_meta_runtime`）双 schema 隔离，发布事务全量校验并通知进程刷新。
   - 表、字段、关联、动作、校验规则、查重合并、字段计算、状态流转、定时规则及表单配置五页签（FCFG-01 / FCFG-01A / FCFG-01B）。
   - 安全管理员受控建表 SQL（保存点执行、失败回滚）与菜单显示条件诊断。
2. **权限与工作流**
   - 目录权限位（读/写/提交/反提交/导出）、表/字段 MASK、字段等级与记录行范围过滤。
   - 多阶段审批流（`AU_PROCESS` / `AU_PHASE`）、待办批复、转派代理、审批通过与业务提交独立重试。
3. **通用模板、报表与门户**
   - 通用列表/对象页/树表/子表、个人视图与收藏、列表批量操作（导入/导出/复制/批改/套打）。
   - 多维分析报表、JRXML 受控套打模板、工作首页门户区块、消息与持久任务调度。
4. **客户关系（CRM）模块**
   - `crm` v5、`crm-workspace` v5 与补充配置：客户（公海规则/回收/分配）、联系人、线索、商机（含看板与状态流转）、报价单（审批）、合同、回款、发票、服务工单及 5 套分析报表。

---

## 二、部署环境要求

- **操作系统**：推荐 Linux x86_64（生产多维报表 `.cus` 打包依赖固定路径 `/usr/bin/7zr`）。
- **数据库与缓存**：PostgreSQL 18（`xhsky_owner` 角色）、Redis（分发缓存）。
- **构建产物**：使用 `make build` 生成 `bin/xh-sky`（不带 `-tags=xhsky_testfixtures`）与 `web/dist`。
- **详细步骤**：参见 [部署运维](部署运维.md) 与 [CRM 示例包说明](../server/samples/crm/README.md)。

---

## 三、发版整理与测试验证摘要

- **代码与分支整理**：
  - 统一 `gofmt`（`internal/meta/ui_binding.go`、`internal/packagebundle/model.go`）及前端 `ESLint`（0 warning）/ `Prettier` / `vue-tsc`；
  - 修复字段跳转所属表单配置区时的瞬态 `/forms/{id}/data-source` 403 竞态；
  - 恢复 `scripts/*.sh` 可执行权限位（`100755`）；
  - 将尚未开工的 V2 规划草案与任务卡分离至独立 `v2-planning` 分支，保持 `v1.0.0` 发布内容纯净；
  - 核查 `README.md` 与 `docs/` 共 37 份文档，0 断链。
- **验证结果**：
  - 前端：`vue-tsc` 0 错误、`ESLint` 0 warning、`Prettier` 全量通过、Vitest 156 个测试文件 / 649 项用例全部通过。
  - 后端：`go vet ./...` 与生产构建通过；20 个 Go 包独立库测试全部通过（`internal/report` 及 `TestF6RReportSnapshotPermissions` 因 Windows 缺少 `/usr/bin/7zr` 未在本地通过；`internal/store` 历史 `TestRename1012*` 与 `internal/app` 15m 超时需在 Linux CI 下按 `go-test.sh` 默认 150m 超时复核）。
  - 本机实测：`http://127.0.0.1:5180/` 部署 `v1.0.0` + CRM v5 及 498 条演示数据，登录、工作首页、表单配置、商机看板、客户新增/编辑均通过。

---

## 四、已知非阻断限制

1. `系统管理` 与 `报表分析` 子系统着陆页暂未配置独立首页链接（显示“网页链接未配置”）。
2. `FCFG-02 ~ FCFG-09` 配置入口继续沿用当前五页签聚合视图；开发平台 Studio（V2）不在本版范围。
3. Windows 本地未安装 `/usr/bin/7zr` 时无法生成 `.cus` 多维数据文件（Linux 生产环境按 [部署运维](部署运维.md) 安装 `p7zip` 即可）。
4. 历史 Go 文件超过 160 字符行长问题（`scripts/check_go_lines.py`）单独排期治理，未在本版夹带全库重排。
