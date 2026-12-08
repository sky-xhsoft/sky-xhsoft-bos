# V2-10 · 菜单首页配置与 Studio 发布工作台

## 1. 任务卡元数据

| 属性 | 值 |
| --- | --- |
| **编号 / 优先级 / 阶段** | `V2-10` · `P1` · Phase 2 |
| **负责端 / 依赖** | 前端 · 依赖 `V2-02`、`V2-03`、`V2-04`、`V2-07` |
| **涉及模块** | `web/src/modules/studio/MenuDesigner.vue`、`PermissionDraftMatrix.vue`、`PublishWorkbench.vue` |

## 2. 需求背景与目标

将 `V2-02`（Diff/409 发布）、`V2-03`（预检/建表 DDL）、`V2-04`（授权草稿/模拟器）与菜单首页编排整合进 Studio 应用内导航，跑通“建模 → 配菜单 → 授权 → 预检建表 → Diff 确认发布”完整闭环。

## 3. 核心界面模块

1. **菜单与首页（`MenuDesigner.vue`，复用 `1064_navigation_urls.sql` 存量列）**：
   - 左侧拖拽编排应用侧栏菜单分组（`sys_tablecategory` / `sys_accordion`）与菜单项（`sys_directory.url`，支持 `table:<name>[?layout=<key>]`、`portal:<id>`、`report:<id>[?template=1]`、`<ns>:<name>[?k=v]` 及默认打开容器参数），同步支持配置 `sys_subsystem.sidebar_style`（存量列 `189126`）；
   - 设置应用默认首页（读写存量列 `sys_subsystem.url` 与 `sys_subsystem.nav_home` `189900`）及可见性策略（二选一：跟随菜单授权 vs 独立子系统白名单）。
2. **授权与诊断（`PermissionDraftMatrix.vue`）**：
   - 复用并升级权限矩阵，明确标注“当前操作写入授权草稿，发布后生效”；
   - 右侧抽屉集成“有效权限模拟器”（调用 `V2-04` 接口）。
3. **本应用变更与发布工作台（`PublishWorkbench.vue`）**：
   - 三段式流程：`1. 只读预检 & 一键建表 DDL` → `2. 字段级变更 Diff 审阅` → `3. 确认发布（携带 expected_revision & candidate_fingerprint）`；
   - 遇 `409 Conflict` 弹出冲突提示并提供“刷新最新 Diff”按钮。

## 4. 验收标准与测试清单

- [ ] 全流程 E2E：从创建 `pm` 应用到 `pm_project` 建表、授权、发布上线，无需切回旧版 `系统管理` 页面即可完成。
- [ ] 发布过程中如发生并发修改，正确捕获 `409` 并提示刷新 Diff，不覆盖他人变更。
