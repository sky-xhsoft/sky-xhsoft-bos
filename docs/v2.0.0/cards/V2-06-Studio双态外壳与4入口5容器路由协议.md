# V2-06 · Studio 双态外壳与 4 入口 5 容器路由协议

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-06` · `P1` · Phase 2（Studio 核心工作台） |
| **负责端 / 依赖** | 前端（含 `webserve` SPA 回退核对）· 无前置阻塞，可与 Phase 1 并行 |
| **涉及模块** | `web/package.json`、`web/src/router/`、`web/src/App.vue`、`server/internal/webserve/` |

## 2. 需求背景与目标

当前 `web/package.json` 未安装 `vue-router`，全部导航依赖 `App.vue` 内部 `module / active / home / actionTarget` 响应式变量，浏览器地址栏恒为 `/`，无法深链分享或保留草稿上下文叠加打开关联单据。本卡引入 **`vue-router@^4`（HTML5 History 模式）**、**Studio 双态顶栏** 及 **4 入口 5 容器统一调度器**。

## 3. 路由架构与存量状态迁移方案

1. **路由模式锁定（HTML5 History 模式）**：
   - `web/package.json` 新增依赖 `vue-router@^4`；
   - 路径空间划分：
     - `/`：按 `portal.home_target` 重定向至业务端工作首页 `/app/home`（未登录时渲染登录页）；
     - `/app/:appKey/...`：业务运行端（如 `/app/crm/table/crm_account`、`/app/crm/portal/crm:home`、`/app/crm/record/crm_account/10?tab=contacts`）；
     - `/studio/...`：开发平台工作台（`/studio/apps`、`/studio/apps/:appKey`、`/studio/apps/:appKey/forms/:table`、`/studio/publish`、`/studio/extensions`、`/studio/trace`）。
   - **服务端 `webserve` 对齐**：核对并确保 `server/internal/webserve`（`xh-sky web`）对所有非 `/api/` 且未命中 `web/dist` 静态文件的 `GET` 请求回退返回 `index.html`（Vite 开发态自带 History fallback）。
2. **`App.vue` 状态平滑迁移**：
   - 将原 `module` / `active` / `home` 改为从 `useRoute()` 派生计算属性，保留原 `openObject` / `actionTarget` 兼容适配器，确保现有 `DataPage.vue`、`CrmHome.vue`、`OpportunityBoard.vue`、`ReportPage.vue` 零破坏接入。
3. **双态顶栏切换**：
   - 业务端顶栏品牌保持 **`SKY-BOS`**，对拥有 Studio/建模能力的用户在右上角展示 `进入 Studio`；
   - Studio 顶栏展示 **`SKY-BOS Studio`**、平台导航（`应用` / `变更与发布` / `扩展目录` / `运行追溯`）及 `切换业务端`。
4. **4 入口统一协议与 5 容器调度器（`ContainerHost.vue`）**：
   - 4 入口语法：`table:<name>`、`portal:<code>`、`custom:<viewKey>`、`record:<table>?id=<id>&tab=<key>` / `new:<table>?default.<col>=<val>&onClose=refresh`；
   - 5 种容器：`drawer-wide`（720px 右侧宽抽屉，支持多级栈叠且保留底层未保存草稿）、`drawer-full`（90% 全屏抽屉）、`push-route`（当前页路由跳转，地址栏同步可复制）、`modal`（640px 居中弹窗）、`blank`（新标签页 `_blank`）；
   - 变量占位符解析：`$ID$`、`$ACCOUNT_ID$`、`$SELECTED_IDS$`、`$USER_ID$`。

## 4. 验收标准与测试清单

- [ ] **深链直达与刷新**：直接访问或 F5 刷新 `/studio/apps/crm/forms/crm_account` 与 `/app/crm/table/crm_account`（含 `xh-sky web` 生产托管模式）均正常加载不报 404。
- [ ] **多级抽屉保活**：对象表单编辑态（未保存）打开 `drawer-wide` 查看/新建子记录，关闭抽屉后底层表单脏数据完好保留，若带 `onClose=refresh` 则仅局部刷新对应关联区。
- [ ] **存量 E2E 兼容**：原 `/` 根入口登录及 v1.0.0 目录点击跳转全部通过回归测试。
