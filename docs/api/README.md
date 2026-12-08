# HTTP API 契约索引

这里的 OpenAPI 文件按领域提供接口片段。一些文件沿用迭代时的标题和扩展字段，路由、权限及响应以当前服务端实现和相应契约测试为准。同一通用接口可能同时出现在多个领域片段中。

| 契约 | 覆盖范围 | 实现入口与补充说明 |
| --- | --- | --- |
| [core](core.openapi.json) | 健康、会话、菜单、元模型、通用数据、文件和时间规则 | [API 装配](../../server/internal/app/app.go)、[权限](../领域/权限与安全.md) |
| [catalog](catalog.openapi.json) | 元数据目录、权限矩阵、动作、导航、布局与系统命令 | [受管导航](../领域/受管导航.md)、[受管动作](../领域/受管动作.md)、[配置包](../领域/配置示例包.md) |
| [favorites](favorites.openapi.json) | 收藏维护和视图操作 | [视图与收藏](../领域/通用模板-视图与收藏.md) |
| [pages](pages.openapi.json) | 受控收藏排序 | [页面布局](../领域/通用模板-页面布局.md) |
| [listops](listops.openapi.json) | 列表范围、执行计划、导入导出、复制、批改、套打、门户 | [列表操作路由](../../server/internal/app/listops_routes.go)、[工作首页与门户区块](../领域/工作首页与门户区块.md) |
| [workflow](workflow.openapi.json) | 工作流模板、审核动作、待办及演示接口记录 | [工作流运行时](../领域/工作流.md)、[状态与审批](../领域/状态流转与审批映射.md) |
| [system](system.openapi.json) | 用户设置、参数、任务队列、任务进度、消息与通知 | [任务与调度](../领域/任务与调度.md)、[提醒与定时规则](../领域/提醒与定时规则.md) |
| [report](report.openapi.json) | 报表查询、生成任务、历史结果、导出和透视 | [报表分析](../领域/报表分析.md) |
| [print](print.openapi.json) | 打印模板选择、附件、偏好与预览 | [打印与 JRXML](../领域/打印与JRXML.md) |

完整的路由注册从 [server/internal/app/app.go](../../server/internal/app/app.go) 开始。新增接口需同时核对对应领域路由、服务端测试和 [web/src/api](../../web/src/api/) 客户端类型。会话和写请求的 CSRF 校验由 [HTTP 中间件](../../server/internal/app/middleware.go) 处理。
