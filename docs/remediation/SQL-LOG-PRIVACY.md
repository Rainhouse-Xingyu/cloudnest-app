# SQL 诊断日志的敏感值隔离

LOG-001 的原 SQL 日志已经使用参数化查询输出，但错误文本仍交给 GORM 原 logger 格式化。MySQL 的重复键错误会在 `Message` 中回显冲突值，参数过滤不能移除错误字符串中的值。独立子进程连接一次性 MySQL，使用生产 `store.NewMySQL` 实际执行重复 INSERT；原测试确认驱动返回 1062 且包含测试用户名，随后发现 stderr 泄漏该值，修复前失败（用例 2.87s、包 4.773s）。原始诊断被测试私有捕获，没有在失败报告中再次打印。

生产连接现使用固定字段的版本 1 逐行 JSON：

| 字段 | 含义 |
| --- | --- |
| version / event | `1` / `database_log` |
| time_utc | UTC RFC3339Nano 时间 |
| kind | 固定的 query_error、slow_query、query_info、orm_info、orm_warning、orm_error |
| latency_ms / rows_affected | 需要记录的查询耗时与影响行数；行数 -1 代表驱动未知 |
| error_class | mysql、canceled、deadline、bad_connection 或 database |
| mysql_number / sql_state | 驱动的数值代码及严格五位大写字母/数字 SQLSTATE（存在时） |

不输出 SQL 语句、绑定值、驱动错误消息、包装错误、ORM 自由文本/可变参数、调用源文件或本机路径。参数过滤仍保留；即使开启 GORM Info/Debug，也只增加固定类型的记录，不恢复原始 SQL。默认仍为 Warn，慢查询阈值仍为一秒；普通 not-found 不输出错误，Silent 模式继续抑制日志。慢查询并非逐请求计数或总吞吐指标，正常成功查询默认不会记录。

`LogMode` 返回共享同一个并发安全输出器的独立级别实例。没有替换进程全局 logger；其他应用日志和业务审计分别维持自己的契约。底层查询的错误返回值保持原样供服务做状态映射，本改造只限制 SQL logger 的输出，不能据此宣称所有 CLI/库/进程 stderr 都已经统一脱敏。旧 SQL 文本日志消费端需要按版本 JSON 更新；调查时依靠错误码、时间与访问日志/业务审计，不能再从 SQL 日志提取用户输入。

修复后的同一实际 MySQL 子进程用例通过（2.87s、包 4.620s）：驱动原错误仍携带测试值，但输出只包含 query_error/1062，实际 `SLEEP(1.05)` 参数化查询也保留 slow_query；两者都没有测试值。父进程不修改全局 os.Stderr，子进程仍受现有一次性库/回环地址/指定测试账号守卫约束。新三项单元测试涵盖禁止调用敏感 String/Error 格式化、级别与错误分类、异常 SQLSTATE 拒绝和 96 个并发记录完整性；store 包 race 2.621s 通过。复现前后 620 项、修复专项前后 622 项源码/运行时指纹分别一致。

全 Go 单元 race、模块校验、vet/build 通过；完整普通 integration 回归 388 项顶层通过、三项模型/GiB/人工 GUI opt-in 跳过（511.024s），622 项指纹相同。该回归先于随后两个原生遥测测试/夹具文件的调度修复；产品 SQL logger 未再改动，最终原生联调另记。本批精确 CI 提交后独立核对，见[机器账本](SQL-LOG-PRIVACY-20261203.json)。没有表迁移、生产库/服务操作或模型变化；不读取延后 G01/G02 正式 Review、不合并 PR。GUI 按用户要求待桌面可用，后台测试继续。
