# 独立测试夹具

当前使用 `make test` 或 `make e2e` 运行隔离测试。Go 脚本为需要夹具的包加载测试资产。E2E 目标生成专用二进制，在 E2E 库依次执行 `install` 和 `fixtures`，夹具包括独立树、过账场景和 CRM 示例。环境变量及分片见[开发指南](../../../docs/开发指南.md#命令)。

## Q4 夹具的历史背景

Q4b1将X05/J02回归迁到固定的 `q4_test_tree_node`、`q4_test_tree_east`、`q4_test_document`、`q4_test_posting`。元数据表ID为971000、971200、973000；树数据971100–971107；单据目录973020、字段973100–973118。`metadata.sql` 及 `schema.sql` 是自包含测试资产。公共 `bb_real_chain` 防循环触发器仍由历史迁移提供。

先用 `xh-sky install` 安装系统目录，再用带测试标签的 `xh-sky fixtures` 加载测试表和元数据并发布运行时投影。Go 调用方可用 `testfixtures.Install(ctx, db)` 安装夹具，用 `Attach(runtime)` 注入测试提交器。过账以execution_id为主键；失败提交器先写过账/单据再返回错误，保留真实回滚和并发重试断言。所有审批命令明确传表名。F031状态保护改用保留的流程模板。

普通生产构建不链接该包。当前 `make e2e` 自行传递 `-tags=xhsky_testfixtures` 并写入独立的 E2E 二进制。测试二进制在执行 `install`、`fixtures`、`migrate`、`publish`、`api`、`worker` 等命令前检查实际连接库和用户，只接受 `xhsky_test`、`xhsky_e2e` 及其合法隔离后缀和 `xhsky_owner`。不要部署带此 tag 的二进制。

### 当时的定向运行记录

下方保留 Q4b1 的本机命令。当前测试路径和命令见上面的开发指南。

```bash
set -a && . ./.env && set +a
export API_PORT=8199 WEB_PORT=5299 XHSKY_ADDR=127.0.0.1:8199 XHSKY_ORIGIN=http://127.0.0.1:5299
export VERIFY_DIR=/home/work/sky-work/verify-cx3/Q4b1 VITE_CACHE_DIR=/home/work/sky-work/vite-cache-cx3
export NODE_OPTIONS=--max-old-space-size=384 GOFLAGS=-tags=xhsky_testfixtures
timeout 3600 flock /home/work/sky-work/locks/heavy.lock bash -c 'env -u NODE_OPTIONS make build && bash /home/work/sky-work/tools/e2e-targeted-cx3.sh \
  e2e/r-big-bb-tree.spec.ts e2e/r-big-bb-logical.spec.ts e2e/d-runtime.spec.ts \
  e2e/m3-integration.spec.ts e2e/t-templates.spec.ts e2e/u-density.spec.ts e2e/x-object-size.spec.ts'
```

夹具只在隔离测试库安装。Q4b3/Q4b9已退役旧树与 `d_demo_document` 生产运行、默认值及适配器；C的历史通知迁移测试保留旧表名作为档案迁移输入。

Q4b2追加独立等待程序/参数972253（q4.test.wait@1），由 AttachJobs 显式注入测试 API/worker。默认2000毫秒，最长5000毫秒；c-foundations 的取消仍须看到 running 后取消。生产 system.wait/120253 已退役，W弹窗的拦截请求使用972253。

Q4b3通过0882退役生产171000/171200树样例；生产Snapshot/Physical/TableIDs及逻辑别名不再包含它们，正常发布拒绝旧ID/名称重入。上述97万段夹具继续独立安装，完整树/逻辑树及隐藏行文件引用回归保留。测试夹具不能用来恢复生产演示数据。
