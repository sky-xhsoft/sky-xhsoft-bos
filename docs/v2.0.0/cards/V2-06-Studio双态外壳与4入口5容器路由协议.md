# V2-06 · Studio 双态外壳与 4 入口 5 容器路由协议

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-06` · `P1` · Phase 2（Studio 核心工作台） |
| **负责端 / 依赖** | 前端 · 无硬件前置，与 Phase 1 并行 |
| **涉及模块** | `web/src/App.vue`、`web/src/router/`、`web/src/modules/studio/` |

## 2. 需求背景与目标

v1.0.0 全部导航依赖 `App.vue` 内存状态，无法深链分享或保留草稿上下文打开子单据。本卡引入 **Vue Router（History/Hash 模式兼容）**、**Studio 双态顶栏** 及 **4 入口 5 容器统一调度器**。

## 3. 前端架构设计

1. **双态顶栏切换**：
   - 业务端（`SKY-BOS`）对具备开发/系统管理员权限的用户展示右上角 `进入 Studio` 入口；
   - Studio 端顶栏展示 `SKY-BOS Studio`、`平台导航`（`应用` / `变更与发布` / `扩展目录` / `运行追溯`）及 `切换业务端` 按钮。
2. **4 入口统一路由协议**：
   - `table:<tableName>`（打开列表或看板）
   - `portal:<portalCode>`（打开门户页）
   - `custom:<componentKey>`（打开已注册前端页面）
   - `record:<tableName>?id=<id>&tab=<tabKey>` / `new:<tableName>?default.*=&onClose=refresh`
3. **5 种打开容器调度器（`ContainerHost.vue`）**：
   - `drawer-wide`（右侧宽抽屉 720px，支持多级堆叠，保留底层表单未保存草稿）
   - `drawer-full`（全屏抽屉 90%）
   - `push-route`（当前页路由跳转，可复制 URL）
   - `modal`（居中弹窗 640px）
   - `blank`（新标签页 `_blank`）
   - 支持变量占位符解析：`$ID$`、`$ACCOUNT_ID$`、`$SELECTED_IDS$`、`$USER_ID$` 及 `onClose=refresh` 局部刷新。

## 4. 验收标准与测试清单

- [ ] **深链刷新**：刷新浏览器 `/studio/apps/pm/forms/pm_project` 或 `/app/crm/table/crm_account` 仍准确还原页面。
- [ ] **多级抽屉保活**：在列表/对象表单未保存状态下打开 `drawer-wide` 关联子表，关闭抽屉后底层表单状态不丢失。
- [ ] **旧入口兼容**：v1.0.0 所有目录链接与动作目标无需改库即可正常打开。
