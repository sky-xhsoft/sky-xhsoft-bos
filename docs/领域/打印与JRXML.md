# 打印模板与 JRXML

> 代码：`server/internal/jrxml`、`server/internal/app/print*.go`、`web/src/modules/print`；示例模板在 `docs/examples/jrxml`。接口：[`print.openapi.json`](../api/print.openapi.json)。

“系统管理 / 其他相关 / 自动打印模板”维护 AD_REPORT 的 O 单对象、L 列表、S 关联明细及主模板。“报表分析 / 报表模板”统一维护 S 统计、L 列表打印、P 单对象打印。保存记录后，AD_REPORT 或报表模板 P/L 可上传 UTF-8 `.jrxml`，由服务端写入 FILEURL 或 ATTR2。下载、替换和生成均重新检查模板记录、附件字段、租户及操作权限。

对象/列表工具栏“打印”是 JRXML 入口。对象只打印当前已保存记录；列表需导出权限，可打印 1–100 条选中记录或当前已应用查询的全部结果。选中打印保留选择顺序，查询打印沿用筛选与排序。不可访问、重复或超限的选中 ID 整批拒绝，查询超过 100 条时提示收窄条件。O/P 模板逐对象生成并重置变量，L 模板合并所取记录。窗口按模板声明展示参数，生成 HTML 后可预览、浏览器打印或另存 PDF；修改模板/参数/记录、生成失败均清除旧预览。输出不改变业务提交状态或打印计数。

A 的 `a_print_template` 维护菜单改名“表格套打模板”，继续服务“更多→套打”；其字段配置与 `a_print_preference` 保留。两个入口使用不同模板和偏好，JRXML 不经过 A 的表格渲染器。

## 选择、缺省与格式

对象打印依次按请求 `template=ba<ID>` 或 `t<ID>`、本人 `ad_user_pref` 的 `<小写表名>.print / template`、同租户同表且启用可读的报表模板 P（ORDERNO、ID 升序）、自动打印模板 O（名称降序、ID 升序）选择。列表工具栏只提供 L，缺省先取适用的个人偏好，再取报表模板 L 和自动打印模板 L。兼容的选中记录 API 也可传 O/P 逐对象打印。原 `cx<ID>` 请求与偏好通过迁移映射解析。S 和母版供关联或生成。失效的对象偏好可显式选择覆盖或恢复系统缺省。

原 AD_REPORT 无 ISDEFAULT 字段；ISMASTER 是主模板。缺省由上述规则与“保存打印偏好”维护。预览不会自动保存偏好。

格式按请求 → 本人 format 偏好 → htm。窗口明确请求 htm；pdf/xls/csv 等历史格式直接报错。浏览器另存 PDF 与原 Jasper 二进制导出不同。报表模板的 ATTR2 只指向本系统保存的附件。统计报表使用报表分析运行和导出。

## 支持的 JRXML 子集

| 能力 | 实现与限制 |
| --- | --- |
| 带区 | title、pageHeader、columnHeader、detail、columnFooter、pageFooter、lastPageFooter、summary；空关联子表可输出 noData。固定高度和元素坐标；首个 title 在页眉前 |
| 分页 | 按纸张尺寸、边距、页眉/页脚预留高度分配完整带区；页眉、列头、列脚、页脚按页重复，末页可替换页脚。超过单页容量的带区报错。预留两种页脚的较大高度 |
| 文本/样式 | staticText、textField；命名 style 及最多8层继承；字号、粗/斜体、前景/背景色、Opaque/Transparent、水平/垂直对齐。统一 Arial/sans-serif，不加载 fontName / PDF 字体 |
| 图形 | 水平/垂直 line、rectangle；1pt 实线，安全十六进制颜色；拒绝斜线、其他线型和图形节点 |
| 字段 | `$F{NAME}` 映射所属表同名小写发布字段；对象 MASK9、列表 MASK7、关联子表 MASK8，并受安全级别/引用可见性限制。缺字段或无权限即拒绝 |
| 参数 | String、Boolean、Integer/Long/Float/Double/Number/BigDecimal 类型；默认表达式、isForPrompting。窗口保留无法静态求值的默认值，用户编辑后才覆盖。最多50项标量、每项4096字符；数字按有限十进制归一化，不模拟 Java 类型宽度。user、userid、ad_client_id、objectid 为系统参数，不能由用户或子模板覆盖 |
| 变量/分组 | Report / Group 重置的 Sum、Count（非null）、Nothing、初值；REPORT_COUNT、PAGE_NUMBER、组名_COUNT；最多8层 group、groupHeader/groupFooter、isStartNewPage。按输入顺序检测分组变化，不按 SQL 或组表达式重排记录 |
| 表达式 | 字符串、普通十进制、null/布尔、F/P/V引用、括号、一元 +/-/!、+-*/%、数字比较、==/!=、&&/\|\|、三元；逻辑及三元短路。字符串参与 + 则拼接，数字字符串在其他数字运算/比较中可转换；不等同 Java 引用相等。没有方法、函数、构造器、脚本、SQL或外部命令 |
| 数值/格式 | 有理数运算，每次结果最多10位小数，输入/结果最多256字符。数字 pattern：0 / #,##0，可带1–8位0/#小数；日期：yyyy-MM-dd、yyyy/MM/dd、yyyyMMdd、yyyy-MM-dd HH:mm:ss。日期接受 ISO/RFC3339、日期8位或上述日期时间文本，保留输入时区，不做用户时区推导 |
| 条件/延迟值 | 元素及带区 printWhenExpression 须返回布尔；固定带区隐藏后仍保留高度。evaluationTime=Now/Report，Report 使用当前报表最终环境；PAGE_NUMBER 的 Report 值为整份父打印文档页数。其他求值时机拒绝 |
| SQL | queryString 永不执行，预览明确提示；顶层数据来自所属表中获授权的选中记录或当前查询。原 SQL 别名/连接/排序/过滤不复现，不能通过参数注入 SQL |
| 安全/资源 | 1 MiB UTF-8 XML、20000节点、24层XML、表达式4096字符/512词元/32层、单表100行、整份输出含子报表500行、最多100次子加载、10000带区、单文档500页、8 MiB HTML。公共 JSON 请求整体另限1 MiB |
| 明确不支持 | image、frame、图表、条码、多栏、动态定位/拉伸、富文本、任意Java、JDBC/dataSource、外部URL/路径/编译jasper、复杂pattern、任意自定义变量计算。未知节点/属性/表达式报错，不静默丢弃 |

XML 拒绝 DTD/实体声明、非 UTF-8 和无效结构；旧模板需要先移除 DOCTYPE。属性 property 只作为元数据忽略；字体相关 PDF 属性不生效；splitType 不使固定带区拆页；纸张方向由明确的宽高决定，内容区宽度按纸张减左右边距计算，columnWidth不另建列。正文长文本按指定矩形裁切；null 始终显示空白，不模拟 isBlankWhenNull=false 的字符串 null。`noData` 仅用于空关联子表；顶层空选中集合拒绝。浏览器字体度量、组孤行处理和版面与 Jasper 不完全相同，应检查打印预览。

HTML 文本转义、CSP 禁止网络/脚本，iframe 无脚本权限。附件有效替换原子保存，非法上传保留旧件；删除记录级联删除附件，无附件版本历史。预览重新鉴权，已显示在浏览器的内容无法追溯收回。

## 受控关联明细

父模板的 `<subreportExpression>"t123"</subreportExpression>` 引用本租户、启用、可读的 S 模板（替换123为实际ID），S 的所属表必须是父对象 **实际可见** 的 AD_REFBYTABLE 页签。服务端校验页签 FILTER、固定外键、父记录权限，通过 aKernel 查询子表行范围和 MASK8；列表打印还要求子表导出权限。不执行模板查询、connectionExpression 或任何 URL 解析。

subreport 独占一个带区，x=y=0，可传 subreportParameter 表达式；系统参数由服务端覆盖，objectid 为当前父ID。子报表最多4层且检测模板引用循环。子报表的逻辑带区展开到父页面，继承父文档页号；其标题、列头/页眉和末页脚（或页脚）只输出一次。父页眉跨子报表分页时保持父记录上下文。重复页眉/页脚内不允许再放 subreport。需要独立子页面尺寸或多列布局的模板明确属于边界外。

## 主模板、同步与 ALLOW_FG

主模板为 ISMASTER=Y、所属表为空且无 MASTER_TEMPLATE_ID；普通/派生模板必须有所属表。派生模板选择同租户、同类型、可读的启用主模板；阻止自身引用及已有派生对象时修改母版身份/类型。AUTO_UPDATE=Y 要求主模板引用。

“按主模板更新”需模板 M 权限，按当前用户可读、对应打印场景的发布字段生成安全 XML 快照。支持 `<!--fields-->`、`<!--column_headers-->`、`<!--text_fields-->`、`<!--object_detail-->`、@TableDescription、@Company（当前租户ID）、@report_name、@title_band_height；@detail_band_height 为0。@sql_main / @sql 清空。每个字段行22pt，列表字段均分500pt宽，最多60字段，超出模板纸张/带区会报错。主模板须为适合这种固定生成规则的模板。

原 `<!--relate_tables-->` / `<!--subreport_sql_param-->` 会生成 SQL/Java 子报表，上传时拒绝并提示改成显式 S 模板引用。预览发现派生附件缺失，或 AUTO_UPDATE=Y 且母版文件/表定义比派生附件新时，只在内存重新生成；读操作不保存。AUTO_UPDATE=N 的已有快照保留，较新的手工上传也保留；显式同步才替换它。没有自动扫描全表、按最大ID选择母版并创建派生记录的后台任务，需明确创建并选择母版。

ALLOW_FG=Y 才显示/允许“直接预览”，仍经服务端生成和沙箱显示，普通“生成预览”始终可用。**源码推断/差异**：已证实旧 getReportTemplates 返回该字段，未找到本机客户端消费逻辑；这里是受控映射，不依赖未公开的旧版插件行为。

## 自造样例、原件缺口与差异

受控 JRXML 模板仅支持安全子集；不支持的元素需显式改写为标准模板节点。API 见 [OpenAPI fragment](../api/print.openapi.json)。

- [表定义](../examples/jrxml/ad-table.jrxml)：可直接用于 AD_TABLE O/L。
- [分组分页](../examples/jrxml/grouped-pages.jrxml)：纯自造字段 CATEGORY/NAME/QTY/DAY，供解释器测试，覆盖带区、组变量、样式、参数、条件、算术、图形、格式及页脚；不是可直接绑定任意业务表的模板。
- [字段母版](../examples/jrxml/list-master.jrxml)：可作为 O/L/S 的合成主模板，按目标表授权字段展开。
- [关联父模板](../examples/jrxml/parent-children.jrxml) / [字段子模板](../examples/jrxml/child-fields.jrxml)：先创建所属 AD_COLUMN 的 S 模板并上传子模板，再把父模板的 t123 改为实际S模板ID，绑定 AD_TABLE 的 O 模板；打印 AD_REPORT 表定义可看到授权字段。
- [对象母版](../examples/jrxml/object-master.jrxml)：按字段逐行展开，字段多时需自行设计合适纸张或改用手工模板。
- Go 测试另合成父/子模板验证循环/上限、空明细、父字段上下文；API 和浏览器测试用真实元数据表验证受控取数及权限。

与原系统的主要差异：Go 受控 HTML 替代 Jasper 编译/填充和二进制导出；受权所属表/关联表替代任意 SQL；仅列明的表达式/布局；启用、授权P模板按ORDERNO/ID确定缺省；母版需显式指定、读时不写库，不自动生成所有表；受控S引用替代Java文件加载；ALLOW_FG 为上述受控映射；@Company为租户ID；附件仅由本系统保存，旧路径不加载。API 见 [OpenAPI fragment](../api/print.openapi.json)。
