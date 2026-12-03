# 管理员运行指标与只读告警

G10/ENG-004 在存活/就绪、访问/SQL 日志和备份恢复之后，补齐固定字段的运行指标及可实际执行的监控命令。本批不安装服务、不接入外部通知平台、不改变业务库结构或生产配置。管理员指标不是公开健康端点，也不充当传输成功、模型质量或 FRP 隧道可用性的证明。

## 运行指标契约

`GET /api/admin/metrics` 要求正常 JWT、Redis 会话和数据库中的当前管理员角色。自定义路径授权不能越过 RequireAdmin；撤销角色后原 JWT 立即失去访问权。所有成功/拒绝响应均设置 `Cache-Control: no-store`。认证前启动 500ms context，覆盖连接池等待；下载和其他路由不使用该期限。它是调用期限，不是系统停顿、操作系统调度或磁盘故障下的硬实时保证。

返回版本 1 JSON，字段只来自固定结构和数值统计：

| 范围 | 主要字段及单位 |
| --- | --- |
| version / instance_started_at | 协议版本 1、当前路由实例计数器开始的 UTC 时间；进程正常只创建一套路由，重建/重启会重置 HTTP 计数 |
| http | completed_requests、in_flight、aborted_handlers、response_bytes；固定 other/1xx–5xx 六类 responses；duration_seconds_sum 与 13 个累积 duration_buckets |
| mysql | available、max_open_connections（0 为无限）、open_connections、in_use、idle、wait_count、wait_seconds |
| redis | available、total_connections、idle_connections、pending_requests、wait_count、timeouts、wait_seconds |
| runtime | goroutines、heap_objects_bytes、runtime_mapped_bytes、gc_cycles |

HTTP 桶上界为 0.005、0.01、0.025、0.05、0.1、0.25、0.5、1、2.5、5、10、30 秒和无界桶（JSON 上界 null）。桶与状态计数在短锁内形成一致副本；数据库、Redis、Go 运行时是随后独立采样，不是跨来源原子快照。响应规模固定，不随用户数、文件数、请求路径或业务历史增长。

中间件不保存路径、方法、用户、IP、参数、请求头/正文、DSN、配置路径或错误文本，不创建高基数标签。记录范围是本路由实例中的所有请求，包括匿名请求及监控自身；当前采样请求计入 in_flight，尚不计入 completed_requests。耗时覆盖处理链，字节是应用响应写入字节，不是链路实际接收字节。2xx 状态不保证文件已完整接收；部分流中止另计 aborted_handlers，并原样重抛 `http.ErrAbortHandler`。普通 panic 先由原恢复中间件转成 500，再计入 5xx；没有吞掉流式中止或将其伪装为成功。

采集器只读取现有连接池的内存统计和 Go runtime/metrics，不查询业务表、Ping 依赖、扫描文件或启动模型。正常认证仍访问其原有数据库/Redis；若它们故障，详细指标可能返回 503，此时独立 `/healthz`、`/readyz` 仍是主要故障信号。池的 available 仅表示可读取统计对象，不代表数据库/Redis 已就绪。最大连接数为 0 不代表容量为 0。

heap_objects_bytes 包含尚未回收的对象；runtime_mapped_bytes 是 Go 运行时管理的映射内存，不是物理 RSS，不包含 Ollama、MySQL、Redis、其他进程或全部 cgo/系统映射。计数器随实例重置，Redis 原始 32 位计数也可能回绕；不能直接将跨重启的累计差当成负载。

## 监控命令与告警

源码中使用 `python3 scripts/monitor-cloudnest.py --help`；发布包随附相同源码与摘要，路径为 `tools/monitor-cloudnest.py`。在 Linux/macOS 上需要 Python 3.9+，不作为 Go 服务启动的强制依赖。仅观察公开探测时无需令牌：

```sh
python3 tools/monitor-cloudnest.py https://cloudnest.example --count 5
```

自建 CA 用 `--ca-file /private/path/ca.pem` 指定，仅影响该连接；不允许禁用 TLS 校验或自动跟随重定向。命令不使用环境代理，目标必须是不带路径、查询、片段和账号密码的 HTTPS origin。通过 `--metrics-token-file /private/path/admin-session` 选择同时读取管理员指标；令牌只能放在当前运行用户拥有、组/其他用户不可读的普通文件中，不能通过符号链接、FIFO 或命令行正文提供。令牌文件最多 16KiB，拒绝控制字符/请求头注入。管理员会话仍按正常到期/注销/撤权规则失效；更新会话文件后需重启观察命令，不会自行续期或扩大权限。

默认采样间隔为每轮结束后 2 秒，I/O timeout 1.5 秒，连续 3 次异常才输出一次 firing；恢复后只输出一次 resolved。间隔/次数/超时有边界校验，不重叠执行后台采样，也不累计无限历史。`--count 0` 表示持续观察，Ctrl-C 退出 130；有限观察最后一轮正常返回 0，异常返回 1，启动配置错误返回 2。I/O timeout 是网络 I/O 期限，不能宣称是 DNS/系统停顿下的绝对墙钟 SLA。

输出逐行版本 1 JSON（event 为 cloudnest_monitor）：固定组件 health/ready/metrics、数字 HTTP 状态或 network/invalid_response、告警状态及经过验证的选定数值。不会打印 URL、令牌、响应错误正文、SSL/数据库错误原文或用户配置。重定向和不可信 TLS 都是失败，不将 HTTP 200 或合法 JSON 本身等同于 ready/正确指标。响应最多 16KiB，拒绝重复键、非有限数和不合法数值。

同时启用管理员指标时，`--mysql-utilization` 默认 0.9：in_use/max_open 达到阈值连续 N 次触发 mysql_pool，max_open=0 时不据此报警。可选 `--heap-limit-bytes` 对 Go 对象堆字节报警，0 为关闭；该阈值必须按部署实测设置，不是整机内存配额。详细指标不可读时，metrics 故障单独报警，不凭缺失观测宣布已有压力告警恢复。本命令只输出本地 JSON，不发送邮件、消息、webhook，不自动重启、清库或停止 FRP；日志轮转、外部告警投递和多实例聚合仍由部署方选择与配置。

## 实际验证与边界

新增真实 TLS/MySQL/Redis 回归先验证旧路由返回 404（包 2.882s 失败），再验证匿名 401、普通/仅获路径授权用户 403、当前管理员 200、撤权 403、固定字段及请求/配置值不泄漏。独占唯一 SQL 连接时约 502ms 通用 503，证明预算覆盖认证等待；首轮实现两项包 4.282s 通过。

Go 计数器 race 单元覆盖普通 panic 500、流式中止继续抛出、字节/累积直方图、16 个真实并发 TLS 请求的 in_flight/完成计数以及修改快照不能污染原计数，app 包 2.924s 通过。四项 Python 协议/文件边界测试通过；它们不替代真实业务验证。

实际命令用私有 CA、真实管理员会话和一次性服务执行：占满 SQL 池使 ready/metrics 失败、连续阈值触发后释放连接并确认恢复；另一场景保留一个可认证连接，以真实 50% 池占用触发配置为 40% 的压力告警，再释放/恢复。两场景 7.44s/4.93s；不可信 TLS、实际重定向零跟随、真实堆指标低阈值告警通过，合计 Go 包 15.575s。40% 和 1 字节堆阈值是逻辑验证，不是生产建议、OOM 或负载性能证明。

首轮监控测试在程序发请求前因夹具相对路径错误失败（包 2.994s），已保留；发布保护首轮因本地命令 PATH 没有 Go 失败，固定工具链重测七项通过，未修改测试容差或保护条件。全Go单元race/vet/build通过；完整普通integration 392项顶层通过、三项模型/GiB/人工GUI opt-in跳过（522.601s）。两项实际慢下载网络回归通过（102.854s），包含HTTP/1.1、HTTP/2停滞释放及32.60秒健康下载，证明指标认证预算没有截断下载。626项Go/Swift/运行时选集及另外5项Python/工作流输入前后分别相同。实际darwin/arm64服务器/Agent包、解包摘要、原生版本命令和包内监控帮助命令通过，工具源码与SOURCE/归档摘要一致。发布输入快照早于本机器账本及最后文档补记，明确为本地dirty产物，不冒称GitHub最终head制品。本批精确CI仍在提交后独立核对，见[机器账本](RUNTIME-METRICS-20261203.json)，不将前批 37806d5 的成功当成本批验收。前批全部 12 项 PR CI 及两条 push 已核实，见 [收据](SQL-TELEMETRY-CI-20261203.json)。GUI 按用户要求待桌面可用，G10/G11 与延后 G01/G02 正式 Review 的约束保持；没有生产数据/服务/模型变更或合并 PR。
