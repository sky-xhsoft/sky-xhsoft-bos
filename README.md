# sky-xhsoft-bos

**元数据驱动的低代码业务平台与工作流引擎（v1.0.0）**

sky-xhsoft-bos 以数据库元数据定义表单、字段、关联、菜单、动作、规则、布局与权限。草稿配置经全量校验与原子发布进入运行投影，由 Go 单二进制服务端与 Vue 3 通用模板引擎共同消费；内置完整的 **CRM（客户关系管理）** 示例包，覆盖从建表、授权、状态流转、审批流到多维报表与看板的完整业务闭环。

- **技术栈**：Go 1.26 · Vue 3 / TypeScript / Vite · PostgreSQL 18 · Redis · Arco Design Vue · AG Grid Community
- **版本基线**：`v1.0.0`（详见 [发布说明](docs/RELEASE_NOTES_v1.0.0.md)）

---

## 核心特性

- **元数据驱动 & 双态发布**：草稿表（`public`）与运行态投影（`xhsky_meta_runtime`）隔离，支持独立校验、受控建表 SQL 与版本化原子发布。
- **通用列表 / 对象引擎**：树形列表、主子多页签（1:N / 1:1）、行内编辑、个人视图与收藏、批量导入/导出/复制/批改、JRXML 受控套打。
- **三层细粒度权限**：目录权限位（读/写/提交/反提交/导出）、表与字段 10 位 MASK、字段访问级别，以及参数化行级数据范围过滤。
- **规则、动作与审批工作流**：字段计算、保存校验、查重合并、状态机流转与终态锁定、受限 JS 沙箱动作（`goja`）、多阶段审批流（`AU_PROCESS`）与代理转派。
- **多维报表与门户工作台**：事实表/维度/度量/参数查询、后台异步导出、多维透视（`.cus`）与可拖拽配置的门户工作首页。
- **开箱即用的 CRM 业务包**：包含客户公海回收、联系人、线索、商机看板、报价审批、合同回款、服务工单及 5 套分析报表。

---

## 界面预览

### 1. 登录与工作首页门户

| 登录页 | 工作首页（待办 / 收藏夹 / 导出目录 / 公告） |
| --- | --- |
| ![登录页](docs/screenshots/01-login.png) | ![工作首页](docs/screenshots/02-work-home.png) |

### 2. CRM 客户关系管理（示例业务包）

| CRM 首页（KPI 与销售漏斗） | 客户树形列表 |
| --- | --- |
| ![CRM 首页](docs/screenshots/03-crm-home.png) | ![客户列表](docs/screenshots/04-crm-accounts.png) |

| 客户详情与关联子表 | 商机看板（多阶段流转） |
| --- | --- |
| ![客户详情](docs/screenshots/05-crm-account-detail.png) | ![商机看板](docs/screenshots/06-crm-opportunity-board.png) |

### 3. 报表分析与系统元数据治理

| 销售漏斗多维报表 | 表与表单配置（五页签聚合） |
| --- | --- |
| ![销售漏斗报表](docs/screenshots/07-report-funnel.png) | ![表单配置](docs/screenshots/08-metadata-form-config.png) |

| 权限组 × 菜单 × 行级数据范围矩阵 | 系统命令与元数据发布台 |
| --- | --- |
| ![组权限矩阵](docs/screenshots/09-permissions-matrix.png) | ![系统命令](docs/screenshots/10-system-commands.png) |

---

## 快速开始（开发环境）

### 环境依赖

- **Go** `1.26.10`
- **Node.js** `>= 24.15`（npm 11）
- **PostgreSQL** `18`（含 `psql`、`pg_dump`，使用拥有 `CREATEDB` 权限的 `xhsky_owner` 角色）
- **Redis**（用于分发数据缓存）
- **Python 3**（用于开发检查脚本）
- **`/usr/bin/7zr`**（Linux 生产/测试环境生成多维 `.cus` 报表包所需）

### 启动步骤

```bash
# 1. 配置环境变量（填写 DATABASE_URL / TEST_DATABASE_URL / E2E_DATABASE_URL 与 >=12 位管理员密码）
cp .env.example .env

# 2. 安装前端依赖
(cd web && npm ci)

# 3. 初始化数据库结构、基础表单与管理员账号
make install

# 4. 分别启动 API、Worker 与前端开发服务
make api      # API 服务：http://127.0.0.1:8090
make worker   # 持久任务与定时调度
make web      # 前端页面：http://127.0.0.1:5180（用户 admin）
```

> **安装 CRM 示例模块**：基础库初始化完成后，可按 [CRM 示例包说明](server/samples/crm/README.md) 安装 `crm-v1.json`、`configuration.hurl`、`crm-workspace.json` 及演示数据 `demo-data.json`。

---

## 生产构建与部署

```bash
# 构建生产二进制 bin/xh-sky（不含测试夹具）与前端静态产物 web/dist
make build
```

服务端单二进制 `xh-sky` 支持以下子命令（详见 [部署运维](docs/部署运维.md)）：

| 命令 | 说明 |
| --- | --- |
| `xh-sky install` / `xh-sky migrate` | 初始化空库或升级已有库（需在 `server/` 目录执行） |
| `xh-sky api` | 启动 HTTP API 服务（默认 `127.0.0.1:8090`） |
| `xh-sky worker` | 启动持久任务与调度器（1–4 并发，`XHSKY_WORKERS`） |
| `xh-sky web` | 托管 `web/dist` 并反向代理 `/api`（默认 `0.0.0.0:5180`） |
| `xh-sky publish` | 命令行触发元数据发布 |

---

## 常用开发与测试命令

| 命令 | 作用 |
| --- | --- |
| `make lint` | 静态检查（Go 行宽/gofmt/go vet，前端 ESLint/Prettier/vue-tsc） |
| `make test` | Go 单元与集成测试（每包独立数据库） |
| `make test-web` | 前端 Vitest 单元测试 |
| `make e2e` | Playwright 浏览器端到端测试（支持 `E2E_SHARDS=1..8` 分片） |
| `make ci` | 执行完整检查与测试流水线 |

---

## 目录结构

```text
server/
  cmd/xh-sky/         单二进制入口（api / worker / web / install / migrate / publish）
  migrations/         PostgreSQL 增量迁移脚本（1000_baseline.sql 起）
  internal/           领域内核（app / meta / published / security / catalog / workflow / report / jrxml / listops / system ...）
  samples/crm/        CRM 配置包、补充请求脚本与演示数据
web/
  src/components/     通用列表、对象页与字段控件
  src/composables/    列表与对象状态管理
  src/modules/        领域页面与扩展组件（catalog / crm / report / print / workflow / listops / portal / system）
e2e/                  Playwright 端到端测试用例
scripts/              开发、构建与测试脚本
docs/                 架构文档、领域规范、OpenAPI 契约与发布说明
```

---

## 文档索引

- [文档首页](docs/README.md) · [项目导读](docs/项目导读.md) · [系统架构](docs/架构.md)
- [开发指南](docs/开发指南.md) · [部署运维](docs/部署运维.md) · [API 契约索引](docs/api/README.md)
- [CRM 示例包说明](server/samples/crm/README.md) · [v1.0.0 发布说明](docs/RELEASE_NOTES_v1.0.0.md)

---

## 开源许可

本项目采用 **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)** 开源协议：

- 允许自由使用、修改与分发源码及衍生制品；
- 任何对本项目的修改、衍生作品（**包括通过网络/SaaS 方式提供服务的修改版本**）在分发或对外提供服务时，**必须同样以 AGPL-3.0 协议完整开源对应源码**。
