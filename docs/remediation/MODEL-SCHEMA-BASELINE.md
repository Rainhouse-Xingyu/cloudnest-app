# 冻结模型结构基线

G10 / DATA-001 的版本化基础，仍在实施迁移引擎。当前 `Migrate` 仍使用原有显式AutoMigrate；本批没有把现有库自动登记为某个版本，也没有改变普通启动或旧迁移行为。

## 已冻结的内容

版本 `20261129_01_model_baseline` 固定38张表、5个Agent身份触发器、1个只读触发器校验过程和3条初始化语句，共47条。SQL保存在 `cloudnest_go/internal/store/migrations/20261129_01_model_baseline.json`，通过Go embed编入程序。`ModelSchemaBaseline` 仅加载与校验目录，没有数据库副作用。加载器固定版本和语句编码SHA，拒绝SQL、过程库名模板、版本或格式变化、未知字段和尾随文档，并返回独立副本；不能通过修改返回值改变以后加载的目录。

该版本的语句校验和为 `f8688bc481665ae4c37d958f202aff421c6c241950b0dc7b1e85017c73cc9a85`。未来模型修改需要新的明确迁移步骤，不能重新生成并覆盖已发布版本。SHA是固定程序与SQL之间的完整性约束，不是对任意外来迁移文件的签名认证。

生成器仅能在受守卫、初始为空的隔离数据库中调用原实现建表；不读项目.env、不导出业务行、不对历史库生成猜测性转换。只允许三个已知初始化表各一行，其他表必须为空。表按真实FK依赖排序，触发器按动作顺序重建；保留SQL mode、字符集和排序规则。首次错误地假设没有FK而拒绝导出，随后读取真实依赖排序，不关闭外键检查。当前独立文件名/存储引用迁移没有混入模型基线。

过程不携带测试账号的DEFINER；由最终创建者拥有。只将已知校验过程内的固定库名十六进制替换为 `{{DATABASE_HEX}}`，重放时从实际所选数据库产生十六进制值，不能注入SQL。没有把源库账号/服务器UUID或临时路径当作部署常量。

## 实际验证

先在一套全新隔离MySQL中导出原实现，再在另一套全新MySQL中执行编译内置的47条SQL，不调用AutoMigrate建表。两者使用同版本服务器上的[结构审计](SCHEMA-AUDIT.md)比较，要求目录指纹完全相同。SHOW CREATE的文本表示可能随服务器版本不同，因此原导出自身校验和与冻结SQL校验和分别校验；执行的始终是编译内置目录，不能执行调用者指定的外来SQL。

其后实际安装原有文件名/存储引用约束，运行只读启动结构检查，再通过真实bootstrap、登录、上传、下载和文件字节比较。模型索引只验证上传后持久排队，不假装运行真实模型。原型和最终运行的源码、日志、时间及目录哈希见[账本](MODEL-SCHEMA-BASELINE-VALIDATION-20261129.json)。新增独立Linux任务同样新建两套数据库、上传合成目录证据；当前提交远端结果独立核对。

本机方法：

```sh
CLOUDNEST_TEST_SCHEMA_CATALOG_EXPORT=/absolute/new-export.json \
python3 scripts/test-macos-backend.py --go-tags integration,schemacatalog \
  --filter '^TestModelSchemaCatalogExport$'

CLOUDNEST_TEST_SCHEMA_CATALOG_REPLAY=/absolute/new-export.json \
python3 scripts/test-macos-backend.py --go-tags integration,schemacatalog \
  --filter '^TestModelSchemaCatalogReplayAndRealAPI$'
```

沿用私有MySQL/Redis和Go测试运行时；Linux对应两次 `scripts/test-integration.sh`，每次会创建新的容器。导出路径必须全新、绝对，文件以0600创建。初始化种子不是用户/密码/文件数据。

## 70ff4f2 的CI与任务预算

该前批的双平台原生、Agent/Keychain、HEIF、漏洞及Linux升级恢复任务通过；后者21.73s/包22.759s。后端实际完整集成507.380s，六项新增结构审计通过；网络97.876s，AI50项零失败、零跳过123.322s并输出PASS。但整个任务最后被取消，末尾两项opt-in编译未执行，不能标为全部CI通过。

读取GitHub检查注释确认：`The job has exceeded the maximum execution time of 15m0s`，执行区间00:51:13–01:06:18 UTC。日志不是测试断言失败；[GitHub任务时限](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idtimeout-minutes)会取消超时任务。本批只把整个后端任务预算改为20分钟，为初始化、全部套件、清理和最后编译检查留出余量。AI专项三分钟、完整集成十分钟及各安全/取消期限保持原值。新结果仍须实际完成后核对，不以增加预算宣称验收通过。

## 尚需完成

冻结目录和新库SQL重放不是完整迁移系统。还需版本账本、历史基线识别与明确采用、迁移计划/前后条件、漂移拒绝、并发迁移排他、DDL中断/恢复及真实旧库升级/回滚验收。MySQL DDL不能笼统宣称事务回滚；本批没有向操作者提供可直接改历史库的新apply命令。灾后会话/设备身份/密钥恢复、其余G10与G11继续，PR不合并。
