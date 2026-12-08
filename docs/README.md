# sky-xhsoft-bos 文档

sky-xhsoft-bos 用数据库元数据定义表单、字段、菜单、动作、布局和权限。发布后的配置由 Go 服务端与 Vue 通用模板消费。CRM 示例展示了一套配置从建表、授权到工作流、报表和页面入口的完整组合。

## 按任务阅读

| 要做什么 | 从这里开始 |
| --- | --- |
| 了解全局和核心数据流 | [项目导读](项目导读.md)、[架构](架构.md)、[数据模型与表结构](数据模型与表结构.md) |
| 搭开发环境、跑测试、加迁移 | [开发指南](开发指南.md)、[测试夹具](../server/internal/testfixtures/README.md) |
| 部署、配置与升级 | [部署运维](部署运维.md)、[v1.0.0 发布说明](RELEASE_NOTES_v1.0.0.md) |
| v2.0.0 开发平台规划与任务卡 | [v2.0.0 文档中心](v2.0.0/README.md)、[PRD](v2.0.0/PRD-v2.0.0-需求规格说明书.md)、[任务卡总览](v2.0.0/任务卡总览与排期.md) |
| 配置一个业务模块 | [配置示例包](领域/配置示例包.md)、[CRM 安装与升级](../server/samples/crm/README.md) |
| 查 HTTP 请求与响应 | [API 契约索引](api/README.md) |

## 领域文档

| 领域 | 规则和入口 | 主要代码 |
| --- | --- | --- |
| 元数据、引用与系统命令 | [草稿和发布](架构.md#元数据草稿与发布)、[引用布局与系统命令](领域/引用布局与系统命令.md) | `server/internal/{meta,published,catalog}` |
| 受管导航、动作与页面目标 | [受管导航](领域/受管导航.md)、[受管动作](领域/受管动作.md) | `server/internal/{app,catalog,managedaction}`、`web/src/{views,modules/catalog}` |
| 权限与记录范围 | [权限与安全](领域/权限与安全.md)、[目录关系权限](领域/目录关系权限.md) | `server/internal/security` |
| 通用列表与对象 | [首屏读取](领域/通用模板-首屏读取.md)、[视图与收藏](领域/通用模板-视图与收藏.md)、[展示配置](领域/通用模板-展示配置.md)、[字段控件](领域/通用模板-字段控件.md)、[页面布局](领域/通用模板-页面布局.md) | `server/internal/{app,query}`、`web/src/{components,composables,views,modules/favorites}` |
| 字段规则与数据质量 | [字段计算与参数](领域/字段计算与表单参数.md)、[表单校验](领域/表单校验规则.md)、[查重与合并](领域/表单查重与合并.md) | `server/internal/{fieldcalc,formrules,recordmerge}` |
| 列表操作 | [列表操作契约](api/listops.openapi.json) | `server/internal/listops`、`web/src/modules/listops` |
| 状态、审批与工作流 | [状态流转与审批映射](领域/状态流转与审批映射.md)、[工作流运行时](领域/工作流.md) | `server/internal/{app,workflow}`、`web/src/modules/workflow` |
| 任务、提醒、参数与消息 | [任务与调度](领域/任务与调度.md)、[提醒与定时规则](领域/提醒与定时规则.md)、[个人选项](领域/门户与辅助功能.md#个人选项的分组与定义计划-h8h11) | `server/internal/{system,schedule,timerule}`、`web/src/modules/system` |
| 报表分析 | [报表配置和多维查询](领域/报表分析.md)、[报表接口](api/report.openapi.json) | `server/internal/report`、`web/src/modules/report` |
| 打印、JRXML 与样例 | [打印模板](领域/打印与JRXML.md)、[JRXML 样例](examples/jrxml/) | `server/internal/jrxml`、`web/src/modules/print` |
| 工作首页、门户与辅助入口 | [工作首页与门户区块](领域/工作首页与门户区块.md)、[下载工具、证书与个人选项](领域/门户与辅助功能.md) | `server/internal/{app,listops,portal}`、`web/src/modules/{listops,portal}` |
| 配置包与 CRM | [配置示例包](领域/配置示例包.md)、[CRM 安装与升级](../server/samples/crm/README.md) | `server/internal/packagebundle`、`server/samples/crm`、`web/src/modules/crm` |

判断当前行为时，请以最新领域说明、路由实现、测试与数据库迁移为准。
