# CloudNest 整改工作台

2026-12-04（UTC）阶段核对：G10按原验收范围进入[代码完成待审](G10-ACCEPTANCE.md)。a2d60ec的12项PR原始日志与两条push均成功，两平台实际DMG/安装复制通过；另外正式App入口的空会话窗口/分享sheet/设置场景与正常退出已验收，未读取已有凭据或替换用户应用。G11转入独立交付分支，十二份材料和最终演示仍未完成；扩展边界/历史数据保护/延后正式Review及不合并PR约束保持。

父提交2b7423b的12项PR原始日志及两条push工作流全部成功：Linux完整410项零跳过/失败634.180s，网络98.595s、AI50项123.651s；双平台原生/Release及全部专项通过，见[收据](VERIFICATION-IO-CI-20261203.json)。新增DMG按后续精确提交独立验收。

2026-12-03（UTC）：[macOS安装镜像](MACOS-DMG.md)新增实际只读DMG校验、挂载App与私有Applications复制的完整清单/严格签名核对，五项拒绝/未挂载设备清理通过。首轮macOS27弃用警告污染plist失败已保留，stdout/stderr分离后真实复验通过。macOS26/27 CI接入同一实际镜像测试，新提交单独验收；没有启动正式入口、替换真实Applications、访问会话钥匙串或进行Apple公证。G10/G11继续，指定Review未读、PR未合并。

2026-12-03（UTC）：数量配额提交 `c00f291` 的全部12项PR原始日志及两条push工作流核实成功，Linux完整406项零跳过/失败（620.999s）、网络2项98.829s、AI50项零跳过121.203s；双平台原生/Release/实际归档和专项恢复通过，见[收据](METADATA-QUOTAS-CI-20261203.json)。后续[共享校验I/O准入](VERIFICATION-IO.md)已先复现缺口，新增四项真实TLS回归及相关单元race通过；最终完整race回归422项通过/3项既有跳过（613.964s），629项范围输入一致；Go全单元race/tagged-vet/build及仓库检查通过，本机darwin/arm64实际发布包/CLI已通过，443项Go/模块/迁移选集匹配；新源码提交后单独核验CI，不以父提交CI代替。G10/G11继续，指定正式Review未读、PR未合并。

2026-12-03：[搜索游标与原生照片分页](SEARCH-PAGES.md)补齐完整筛选范围/用途绑定、插入上界、锚点复核、旧协议明确上限及认证前期限；10001 行真实 TLS 和 127 张 JPEG/55 动态候选的 Core/Go 初轮通过，最终回归/新 CI 单独核对。扫描/索引成本与 GUI 仍开放。上一时间迁移提交 1f034b5 的全部12项 PR CI 原始日志及两条 push 工作流已核实成功（[收据](MYSQL-TIME-EXECUTION-CI-20261203.json)）。G10/G11 和延后 Review 约束保持。

2026-12-03：[历史时间执行与回滚](MYSQL-TIMESTAMPS.md)新增独立请求、事务原值核对、审计绑定回执及重取、逆向 CAS 和索引代次。真实 SIGKILL、审计失败与两种 SQL 快照恢复已在临时库验证；完整回归/新 CI 单独核对。上一运行指标提交 8d6a4aa 的 12 项 PR CI 原始日志和两项 push 工作流全部通过（[收据](RUNTIME-METRICS-CI-20261203.json)）。当前桌面不可解锁，分页 GUI 待测；总 Goal、G11 和延后 Review 约束保持不变。

2026-12-02 树查询：[273节点真实TLS移动](BATCHED-TREE-READS.md)子项SELECT由546降为6，七项专项及完整普通integration标签回归381项顶层通过、三项模型/GiB/人工GUI opt-in跳过，包495.894s，608项指纹相同。上一访问日志提交77f9d4f的12项CI/原始日志全部通过（[收据](HTTP-ACCESS-LOGS-CI-20261202.json)）。新树源码CI独立核对，FILE-009普通列表分页/搜索规模及G10/G11继续。

2026-12-02 身份收口：[旧FRP用户JWT执行路径](FRP-LEGACY-RETIREMENT.md)在未登记设备上真实复现三接口200/队列和状态改变，已停用并保留旧数据；专项与扩展回归通过，完整普通回归379项通过/三项opt-in跳过（512.457s）；4794da8全部12项CI与原始日志也通过（[收据](FRP-LEGACY-CI-20261202.json)）。892e3b5的12项CI原始日志全绿（[收据](BACKEND-RELEASE-CI-20261202.json)），其实际CI发布包后端也完成旧版TLS升级和SQL/文件恢复（[实测](BACKEND-CI-ARTIFACT-20261202.json)）。G10/G11与延后Review约束保持不变。

2026-12-02 发布包后续：90011dd十项CI及原始日志全通过，两平台实际执行新归档解包/七类拒绝并上传清单，见[收据](MACOS-PACKAGING-CI-20261202.json)。Go后端与Agent的独立发布材料及其他G10/G11工作继续。

2026-12-02 检查器后续：5fa1a48十项CI与原始日志全通过，见[收据](MACOS-KEYBOARD-CI-20261202.json)。后续归档解包复核与七类拒绝已在本地实际产物通过，新CI独立核对；G10/G11继续。

2026-12-02 后续核对：dec1e80全部十项CI与原始日志通过，含AI50项零跳过及新增模型标签编译；实际模型推理在本地完成，见[精确CI收据](MODEL-TRANSFER-LOAD-CI-20261202.json)。G10原生辅助功能及发布验收继续，整个Goal保持进行中。

2026-12-02 最新G10核对：[模型迁移排序规则兼容](MODEL-MIGRATION-COLLATION.md)已复现并修复cb37ac6完整后端九个CLI/服务误拒绝。23项迁移、12项受影响回归及三代实际初始化/升级演练通过；2d9bc93的全部九项CI和原始日志已核实通过，见[CI收据](MODEL-MIGRATION-CI-20261202.json)。新增[灾后凭据恢复](DISASTER-RECOVERY.md)在1279595的九项CI全部通过（[收据](RECOVERY-CI-20261202.json)）。后续钥匙串状态副本和运维探测已完成本地验证，新提交CI单独核对；cb37其他任务/双平台原生通过不抵消其后端失败。原机器记录保留，整个Goal仍继续，指定Review未读取、PR未合并。

基线：`cloudnest` / `cbad48baded392fd214150545c5ef861cecc030d`，审查日期 2026-10-21（Asia/Shanghai）。

用户粘贴的任务正文是执行要求。Downloads 中两份参考文档未找到，因此未作为代码事实或额外授权依据。保留 Go 分层单体与现有数据，iOS 仅作为历史参考；macOS 在独立目录开发。

- [里程碑与验收](MILESTONES.md)
- [问题登记表](ISSUES.md)
- [基线验证报告](BASELINE.md)
- [测试执行方法](TESTING.md)
- [G01 安全整改与升级边界](G01-SECURITY.md)
- [现有客户端 API 权限兼容性](CLIENT-API-COMPATIBILITY.md)
- [设备身份边界设计](DEVICE-IDENTITY-DESIGN.md)
- [受控账号恢复与会话撤销](ACCOUNT-RECOVERY.md)
- [灾后隔离、密钥与独立凭据恢复](DISASTER-RECOVERY.md)
- [Agent状态副本与原生钥匙串恢复边界](KEYCHAIN-RECOVERY.md)
- [服务存活与依赖就绪探测](OPERATIONAL-HEALTH.md)
- [结构化HTTP访问日志、隐私与运维消费](HTTP-ACCESS-LOGS.md)
- [G02 文件一致性与递归安全](G02-FILE-CONSISTENCY.md)
- [目录树按层批量读取与查询数复现](BATCHED-TREE-READS.md)
- [只读文件名称约束预检](FILE-NAME-AUDIT.md)
- [版本化活动文件名唯一约束](FILE-NAME-MIGRATION.md)
- [文件对象发布与版本引用](BLOB-VERSION-CONSISTENCY.md)
- [存储引用审计与版本化保留约束](STORAGE-REFERENCE-MIGRATION.md)
- [物理读取租约与生命周期边界](STORAGE-READ-LEASES.md)
- [显式托管与分阶段 GC](STORAGE-GC.md)
- [容量计量、账本与上传预留](STORAGE-QUOTA.md)
- [G03 传输引擎与完成回执](G03-TRANSFER.md)
- [不可变分片与上传入口预算](STABLE-CHUNKS.md)
- [上传临时对象登记、容量与回收](TRANSFER-REGISTRY.md)
- [上传下载速率策略](TRANSFER-RATE-POLICY.md)
- [零字节文件上传](EMPTY-UPLOADS.md)
- [上传暂停、继续与代次隔离](UPLOAD-CONTROL.md)
- [下载身份、完整性与续传约定](DOWNLOAD-INTEGRITY.md)
- [ZIP 源校验、临时预算与回收](ARCHIVE-TRANSFERS.md)
- [缩略图解码资源边界](THUMBNAIL-RESOURCES.md)
- [缩略图持久缓存与回收](THUMBNAIL-CACHE.md)
- [大文件恢复与性能验收](TRANSFER-PERFORMANCE.md)
- [下载写入期限与连接释放](DOWNLOAD-WRITE-BOUNDS.md)
- [G04 持久索引任务与实现边界](G04-AI-INDEXING.md)
- [混合检索、精确向量索引与规模证据](AI-HYBRID-SEARCH.md)
- [独立自然照片质量、模型包装差异与视觉失败诊断](AI-NATURAL-PHOTOS.md)
- [视觉默认模型选择、真实矩阵与升级兼容](AI-MODEL-SELECTION.md)
- [摘要/助手统一生成与源授权提交边界](AI-GENERATION.md)
- [AI响应EOF与取消结果交接](AI-RESPONSE-CANCELLATION.md)
- [PDF原生失败诊断与Linux重复验证](PDF-NATIVE-DIAGNOSTICS.md)
- [Linux PDF原生限制与Go分配窗口](PDF-NATIVE-LAUNCH.md)
- [真实模型与HTTP/2并发下载负载](MODEL-TRANSFER-LOAD.md)
- [G10稳定性与剩余验收](G10-STABILITY.md)
- [原生键盘与检查器辅助功能实测](MACOS-KEYBOARD-ACCESSIBILITY.md)
- [macOS发布归档与解包签名/内容复核](MACOS-PACKAGING.md)
- [Go后端/Agent独立发布与真实包内进程验收](BACKEND-RELEASE.md)
- [历史空间实际升级与离线恢复](WORKSPACE-UPGRADE-RECOVERY.md)
- [数据库只读结构审计与漂移比较](SCHEMA-AUDIT.md)
- [冻结模型结构SQL基线与新库重放](MODEL-SCHEMA-BASELINE.md)
- [只读模型迁移审查计划](MODEL-SCHEMA-PLAN.md)

状态定义：待做、进行中、代码完成待审、验收完成、外部阻塞。代码存在、构建通过、单项测试通过均不等同于业务验收完成。每个后续 PR 必须更新问题、测试结果及本表，保留失败和未执行项。

G00 已提交 [PR #1](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/1)，G01 持续更新 [PR #2](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/2)，#2 的 base 是 #1 的分支，两者仍为未合并草稿。已核实 #1 的原始漏洞基线失败、#2 首批代码 `cee6db8` 、审查修复 `c61f337`、登录限流 `38416ad` 及账号恢复 `588a187` 的构建/测试/漏洞 CI 全通过；后续提交以对应 SHA 的 PR checks 为准。

G01 本次补齐自定义权限下的会话查询/注销、随机 JTI、客户端 API 契约测试及 Redis 原子登录限流。受控密码恢复/会话撤销已实现，17 项本地集成及迁移回归通过，G01 代码完成待审，最终提交 CI 单独核验；设备身份边界设计已记录，G05 实现前仍保留风险项；下一阶段按依赖推进 G02 文件一致性。G02 已实现命名隔离/事务锁、递归权限整改、版本化活动名称唯一约束及对象/版本一致性整改；追加存储引用审计、两步 RESTRICT 外键、读取租约及显式托管/分阶段 GC，容量账本与上传预留已接入，116 项本地集成回归通过，已提交独立 [PR #3](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/3)，base 为 PR #2 分支；未登记候选崩溃对账、稳定传输协议、目录继承和真实库升级演练仍在推进。G02–G11 未完成，整体目标保持进行中。所有生产数据迁移、旧凭据轮换、真实 FRP 服务器访问和最终发布必须在有相应凭据/授权后执行。

G03 独立 [PR #4](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/4)（codex/g03-transfer-foundation，base 为 PR #3 分支）已追加完成回执/结果复用、不可变分片/入口预算，140 项本地完整集成回归通过；[传输报告](G03-TRANSFER.md) 记录协议、升级及尚未完成的验收。G02 的 a4eaaf0 远端 PR/push 构建、单元/集成及漏洞扫描均已通过。

G03 后续追加持久候选登记、上传临时卷容量、FD 锁/租约、取消/过期回收与维护 CLI，见 [临时对象协议](TRANSFER-REGISTRY.md)。覆盖分片/合并，ZIP/缓存预算及完整传输验收仍待做；此前 140 项是上一批证据，本批 162 项 race 集成通过（256.612s），结果另记 TESTING，不能混用。

G03 又补齐请求参数不可提速、全局/个人高峰只能叠加收紧、所有下载/Range 共用响应限速、坏策略拒绝及流中错误终止，见 [速率协议](TRANSFER-RATE-POLICY.md)。十项新增集成及完整 172 项 race 回归已通过，CI 以 PR 精确提交为准。每次传输限速不等于聚合带宽治理，后者仍待做。

G03 现已支持真实零字节上传（明确 size=0、零分片、直接完成），统一零字节配额/最小临时登记及原回执，见 [空文件协议](EMPTY-UPLOADS.md)；完整 184 项 race 集成已通过（236.112s）。G03 尚有暂停继续、下载恢复和性能/资源治理验收，整体目标保持进行中。

G03 后续已接入真实 pause/resume、期望代次 CAS、在途句柄/提交隔离及暂停检查点保留，见 [控制协议](UPLOAD-CONTROL.md)；完整 196 项 race 集成通过（270.415s）。新 schema 须显式迁移，旧写实例不可混跑；客户端暂停 UI、下载恢复和性能验收仍未完成。

G03 已追加同一已校验 FD 发送、强 ETag/完整表示摘要、保守 If-Range 和视频/预览统一限速，并修复缩略图同秒旧缓存及并发发布；完整 206 项 race 集成通过（278.936s），见 [下载协议](DOWNLOAD-INTEGRITY.md)。客户端安全续传、整文件预校验成本、大文件与聚合资源验收仍待做，本批不新增数据库字段。

G03 后续已将普通/批量/公开 ZIP 接入共享临时卷、写前持久增长、活动准入、FD/租约与统一回收，并逐项校验实际复制的源内容；内嵌 ZIP 无额外磁盘包。协议见 [归档传输](ARCHIVE-TRANSFERS.md)，完整回归结果另记 TESTING。缩略图缓存/数量配额、客户端恢复及大文件/聚合资源验证仍未完成。

ZIP 批次最终完整 219 项 race 回归通过（308.177s），单元、四目标后端构建与仓库检查通过；G03 仍进行中，PR/CI 按最终提交核验。

G03 已追加缩略图源体积/头读取/像素上限、进程内解码数量与估算内存准入、有界等待和协作式取消，见 [缩略图资源边界](THUMBNAIL-RESOURCES.md)。持久缓存磁盘预算/淘汰及实际峰值内存仍未完成；最终完整 224 项 race 回归通过（321.014s），结果见 TESTING。

G03 后续将新缩略图缓存接入共享传输卷、独立字节/条目预算、不可变缓存代次、24 小时保留、读取 FD 锁、压力 FIFO 淘汰与统一回收，见 [缓存协议](THUMBNAIL-CACHE.md)。新增 cache_key/唯一索引须显式迁移并同步更新全部实例/worker/CLI；旧未登记缓存保留。最终完整 237 项 race 回归通过（324.857s），证据及未验收范围见 TESTING，整体目标保持进行中。

G03 已完成独立 1 GiB 真实服务验收：16 × 64 MiB 上传在半程暂停/重启后继续，下载取消后强 ETag/Range 接续并校验完整摘要；分片上传 9.741 MiB/s、下载 9.890 MiB/s，两个服务进程 RSS 峰值约 29.4 MiB。方法和局限见 [性能报告](TRANSFER-PERFORMANCE.md)，普通 237 项 race 套件保持独立。单次本机结果不替代聚合带宽、多实例/HTTP2、冷盘 IO 或生产客户端验收。

G03 已补齐下载写入/刷新 30 秒期限、上下文取消唤醒和最终刷新错误传播；独立真实网络套件覆盖 HTTP/1.1、TLS HTTP/2、超时租约释放/同连接后续 Range 与健康低速长下载，见 [写入期限](DOWNLOAD-WRITE-BOUNDS.md)。完整回归另揭示 macOS 首次并发创建卷锁文件的 ENOENT，已改独占创建后打开现存 inode，保留失败记录和原断言；最终验证结果见 TESTING。

本批最终普通 237 项 race 回归通过（329.401s），独立网络两项通过（106.183s），空文件并发完成重复 30 轮通过；完整失败诊断和验证边界已保留于 TESTING。

G04 已提交独立 [草稿 PR #5](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/5)（base 为 PR #4 分支）：上传事务与持久索引任务原子提交，增加租约领取/重试/代次隔离/结果事务；移除吞错的上传后 goroutine。初始 4c9c6d6 检查点仅排队，其远端 CI 已全通过；后续已接入实际文本/切块/embedding 和原子向量保存、服务 worker 生命周期，后续又接入精确向量/关键词融合、权限与代次复核、原文片段及模型故障降级，10k 向量实测通过；状态/历史重建 API 与版本/复制/恢复/扩展名增量已接入；DOCX/XLSX/PPTX 有界解析与摘要接口复用已接入；PDF 文本/扫描页 OCR 与摘要复用已接入；JPEG/PNG/GIF 视觉/EXIF 日历已接入，其余图片格式/旧二进制 Office/完整评估仍待完成，详见 [G04 记录](G04-AI-INDEXING.md)。G03 最新 a34ba25 的 PR/push CI 均已通过，Linux 网络夹具修复不改变产品源码。

- [AI 索引状态与历史重建 API](AI-INDEX-CONTROL.md)：游标、错误诊断、所有权、代次 CAS 与整批回滚。

- [文件变更与增量索引](AI-INDEX-INCREMENTAL.md)：版本、复制、回收恢复、扩展名变更及事务失败回滚。

- [Office 提取与资源边界](AI-OFFICE-EXTRACTION.md)：OPC 关系、结构化文本、三种真实文件、错误与准入限制。

- [PDF 提取与扫描页 OCR](AI-PDF-EXTRACTION.md)：独立解析进程、平台资源限制、实际视觉转录与剩余边界。

- [图片视觉索引与 EXIF 日历](AI-IMAGE-INDEXING.md)：真实像素、共享解码预算、结构化输出、来源字段和拍摄时间语义。

- [手动 OCR 统一与源身份](AI-MANUAL-OCR.md)：有界 EXIF/GPS、实际像素、撤权/换版隔离和原子成功记录。

- [六类检索效果评估](AI-RETRIEVAL-EVALUATION.md)：固定标签/开发集与保留集、真实模型排序和失败报告、候选门槛校准；更大独立语料与误匹配仍待完善。
- [有界重排](AI-RERANK.md)：可选实际 token 评分、整批回退及推理后的权限/源复核；实际 v1 排序回归通过，扩展 stress-v2 因近似误匹配及超时失败；专用模型仍在评估。

2026-10-30：静态 WebP 的有界解码与 EXIF 已接入，验证范围及其余格式边界见 [WebP 说明](AI-WEBP.md)。不改变 G04 进行中状态。

2026-10-30：新增可选单主图 HEIC/HEIF 原生解码及实际索引/OCR/缩略图，macOS 真实链路通过；Linux 原生与复杂容器仍待验收，见 [HEIF 记录](AI-HEIF.md)。G04 继续进行中。

- [G05 设备注册、轮换、撤销和心跳](G05-DEVICE-IDENTITY.md)
- [G05 Go Agent 运行、约束与真实隧道验收](FRP-AGENT.md)
- [G05 Agent Keychain、状态加密与旧状态迁移](FRP-AGENT-VAULT.md)
- [G05 注册诊断与持久快照](FRP-AGENT-DIAGNOSTICS.md)

G05 在 [PR #6](https://github.com/Rainhouse-Xingyu/cloudnest-app/pull/6) 继续推进，基于 G03。独立身份、配置加密/迁移、持久命令与 Go Agent 已接入。实际 CLI 三种隧道、重启、frps 重连及 Agent SIGKILL 回收/重启通过；监督进程丢失时拒绝重复启动。Agent Keychain 与持久状态加密已接入，已验证 macOS 用户 launchd 自动重启与三条隧道恢复；已移除运行配置中的认证 token，并接入本机注册诊断和持久回执；Linux 用户 systemd 异常恢复、逐映射状态和上游 TCP 可达性已验证。真实公网三隧道及启停、重启、清除和重新部署也通过，纯 HTTP 域名路径仍待确认，见 [公网验收](FRP-PUBLIC-ACCEPTANCE.md)。

- [FRP 配置加密、密钥轮换与历史迁移](FRP-CONFIG-ENCRYPTION.md)

- [FRP 持久命令、配置领取与执行回执](FRP-DURABLE-COMMANDS.md)

G05 已追加映射事务分配、归属锁后复核、规范域名数据库唯一约束及原子审计，见 [映射预留与升级](FRP-MAPPING-RESERVATIONS.md)。全局端口池仍沿用旧 API 范围，服务器登记与运行配置占用已在后续接入，多服务器映射作用域已接入，历史占用对账尚未完成，FRP-004 保持开放。测试及 CI 以 TESTING 中的实际记录为准。

G05 设备更新/删除已移入授权与审计事务，删除改为保留历史和端口预留的退役，支持受归属保护的退役列表/元数据。新增退役撤销/命令取消触发器和 v2 校验例程，见 [退役协议](FRP-DEVICE-RETIREMENT.md)；离线占用确认与释放仍未完成。

G05 新增[服务器登记与版本](FRP-SERVER-REGISTRY.md)：私有服务器凭据修订、固定版本生成、回滚/部署归属校验及两类密文轮换。现有全局端口预留仍保留，运行占用已接入，按服务器分配已接入，历史占用对账尚未完成。用户指定的 G01/G02 正式 Review 留待整个 Goal 完成后读取，执行顺序见[延后审查记录](DEFERRED-REVIEWS.md)。

G05 已加入[停止并清除 Agent 恢复配置](FRP-FORGET-CONFIG.md)的排他命令和持久回执，供后续资源占用释放使用；首次有效成功回执现可原子释放匹配身份代次的运行占用；服务器级映射已接入，历史占用对账继续推进。

2026-11-12：新增[运行配置资源占用](FRP-RUNTIME-RESERVATIONS.md)。部署入队登记与首次清除回执释放使用同一事务，映射删除、普通 stop、超时和凭据变化不再被视为可释放证据。全局映射约束保留，服务器分配与历史 unknown 占用的受控对账仍待完成。

2026-11-13：正值服务器作用域/策略范围分配与复合唯一索引已实现，历史零作用域仍全局重叠。独立公网验收使用操作者准备的测试实例，见 [验收说明](FRP-PUBLIC-ACCEPTANCE.md) 和 TESTING 的实际结果。

G06 在独立集成分支同时接入 G04 与 G05 的代码，保留 AI worker 生命周期、Agent TLS 和两套 Schema 检查。G04/G05 草稿 PR 保持独立，集成分支用于验证合并后的接口、迁移和后续后端改动。

- [G07 原生 macOS 骨架与真实会话联调](G07-MACOS-FOUNDATION.md)
- [MySQL 新连接时间协议与历史迁移边界](MYSQL-TIMESTAMPS.md)
- [macOS 版本历史、固定版本下载与追加式恢复](MACOS-VERSIONS.md)
- [绑定目标的版本上传与初始化取消](VERSION-UPLOADS.md)
- [原生传输速度与确认进度](MACOS-TRANSFER-SPEED.md)
- [旧预览任务只读兼容与跨进程书签验证](MACOS-LEGACY-PREVIEWS.md)：保留旧文件和原 journal，不把历史文件导入可删除缓存；失败、最终 GUI 与精确测试范围单独记录。
- [原生权限变化、会话撤销与真实响应中断](MACOS-PERMISSION-NETWORK.md)：实际管理 API 撤回/恢复、原任务重试、强 ETag/Range 续传及环境到期失败记录。
- [原生连续下载、GiB 跨进程恢复与 GUI 内存验收](MACOS-LARGE-FILES.md)：保留首轮观察器失败与最终成功原始报告；普通单用户暖盘结果不替代断电、多卷及聚合资源验收。a50e762 精确 CI 已全通过，本批另核验，G08/总 Goal 继续进行中。


G08 3939be8 的双平台原生与完整后端 CI、新版本上传 GUI 已通过；随后补齐有界历史双向分页，每次继续核对权限及当前版本，原生固定 50 项并替换页面，实际 Core/Go 与 56 版 GUI 已通过。本批精确 CI 另核验，整体 Goal 继续进行中，见 [分页说明](VERSION-HISTORY-PAGES.md)。


G08 837affd 的双平台原生及完整后端 CI 已全通过。后续 Finder 双文件拖入/字节回读、批量操作、深浅色和原生分屏布局已有实测；独立核对修复了操作意图跨账户和迟到响应污染新会话的问题，五项边界回归及真实双账户联调通过，见 [操作身份](MACOS-OPERATION-IDENTITY.md)。新提交 CI 单独核对，其余 G08/全项目要求继续推进。

G08 的 367accc 精确双平台原生及完整后端 CI 已全通过，PR #9 保持草稿。G09 已在独立分支接入首批原生 AI 检索、片段/来源、索引重建和结果下载，真实模型及 GUI 有对应证据；FRP/协作/分享/设置继续实施，见 [G09](G09-MACOS-EXTENSIONS.md)。整个 Goal 未完成，未读取延后正式 Review，未合并任何 PR。

G09 的 AI 首批 1fb531e 精确 macOS 26/27 与完整后端 CI 已全通过；后续新增 [FRP 只读原生管理](MACOS-FRP.md)已完成真实服务和两轮 GUI 验证，写操作仍在实施。新批次远端 CI 单独核对；模型并发资源失败如实保留，G10 峰值门槛仍开放。

G09 af4f3ef 的双平台原生与完整后端 CI 已全通过。后续已接入[原生 FRP 命令与回执恢复](MACOS-FRP-COMMANDS.md)，真实 Agent/官方 FRP 五操作及三隧道 GUI 通过；恢复的 2B 视觉模型通过同一像素/OCR/日期/权限用例，4B 失败与资源边界保留。当前批次 CI 发布后核对，FRP 编辑/注册及其他 G09–G11 工作继续。

G09 da24d87 的双平台原生与完整后端 CI 已全通过，日志确认实际执行原键回执恢复。后续[服务器登记/版本编辑](MACOS-FRP-SERVERS.md)已完成真实接口和 GUI，最终完整联调 76.824s、Universal Release/双架构/签名通过。新提交 CI 另行核对；设备/映射/注册、配置流程及 G09–G11 继续。

G09 04539b7 的双平台原生及完整后端 CI 全通过；后续[配置预览/保存/历史复制](MACOS-FRP-CONFIGS.md)已完成真实 Agent GUI 生成—两次独立部署—三隧道—停止，最终夹具正常退出（320.407s），完整联调 78.521s、Universal Release/双架构/签名通过。首轮过期夹具失败单独保留，新提交 CI 发布后核对。设备/映射/注册及其余 G09–G11 继续。

G09 95da960 的双平台原生和完整后端 CI 已全通过。后续[设备管理与退役](MACOS-FRP-DEVICES.md)已补齐原生新增/条件编辑/清空地址/保留详情，实际 GUI 与 API 一致；设备七项 race、最终完整联调 84.489s、Universal Release/双架构/签名通过。新提交 CI 单独核对；映射/注册、其他扩展及 G10/G11 持续推进。

G09 f5d09bc 的双平台原生与完整后端 CI 已全通过。后续[映射管理](MACOS-FRP-MAPPINGS.md)完成原生新增/条件编辑/移除、旧全局兼容与实际三协议隧道；删除资料不自动停止隧道，单独停止后新心跳/端口符合预期。最终 GUI 夹具正常退出（507.830s），完整联调 80.404s、Universal Release/双架构/签名通过，新提交 CI 另核对。注册及其余 G09–G11 继续，未读取指定正式 Review，未合并。

G09 d8cb382 的双平台原生和完整后端 CI 全通过。后续[Agent 注册/撤销](MACOS-FRP-ENROLLMENT.md)已完成当前密码/会话区分、一次码遮罩及真实 GUI→Agent CLI 兑换/心跳→撤销后自行认证拒绝退出。完整联调 73.955s、Universal Release/签名通过，私有 GUI 服务正常退出（370.202s）、七端口全关；精确新提交 CI 另核对。协作/分享/设置、扩展 AI 与 G10/G11 继续。

G09 9bd004a 的双平台原生和完整后端 CI 全通过。后续[协作空间](MACOS-WORKSPACES.md)接入独立根、只读/写入角色、真实传输与成员条件修改。创建/复制、旧角色拒绝、刷新后保存/移除、查看者下载/编辑者上传/撤销页面清理均有独立 GUI 证据；失败行高、顶部裁剪和过期样本保留，最终系统工具栏布局通过。完整联调 81.381s、四项 Workspace race 4.695s、Universal Release/双架构/签名通过；新提交 CI 另核对，单文件授权、分享、设置、扩展 AI 与 G10/G11 持续推进。

G09 [单文件协作者](MACOS-FILE-COLLABORATORS.md)已接入所有者添加/条件改派/撤销与读取者只查看，真实 API/race/双账户原生窗口和完整 Swift/Go 81.987s 通过。空间提交 58e2826 原生 CI 全通过；后端首轮扫描 PDF 故障状态不符，原始失败和本机通过复查分开保留，Linux 重试待核对。分享/设置、扩展 AI 及 G10/G11 持续推进。

G09 [分享管理](MACOS-SHARES.md)已接入原生创建/限制/复制/撤销和按当前授权显示文件名；完整原生联调 89.420s、七项分享 race、Universal Release/双架构/签名及最终 GUI 通过。接收分享的原生打开/流式下载仍继续，独立匿名 HTTP 不替代该界面。9948d10 原生 CI 全通过，后端缩略图测试同步竞争已补三次真实复查，原 PDF CI 失败仍保留；新提交双类 CI 按精确 SHA 核对。设置、扩展 AI 和完整 G10/G11 继续。

2026-11-24：G09 [原生分享接收端](MACOS-PUBLIC-SHARES.md)支持未登录打开/来源确认、隔离提取码请求、系统保存面板、流式校验/重名保护及取消清理。普通 Swift 90 注册/66 实际/24 跳过，完整真实服务 race 136.057s、Universal Release/签名和未登录复制粘贴下载 GUI 通过，实际 78 字节/摘要及额度一致，临时服务正常退出 200.34s。分享管理 ea4c42d 双平台原生与完整后端 CI 已全绿；原 PDF 失败原因仍未确认，后续通过单独保留。设置、扩展 AI、G10/G11 继续。

2026-11-25（UTC）：G09 [原生设置](MACOS-SETTINGS.md)新增系统公开配置、管理员逐项条件保存和个人高峰时段；相关写入与审计在原策略锁事务中比较旧值，旧客户端保持兼容、不迁移表。普通 Swift 97 注册/72 实际/25 跳过，设置专项 race 23.959s、完整原生联调 140.016s、双架构 Release/签名和真实两账户 GUI 通过。两个旧表单冲突/刷新、跨午夜及普通账户系统只读均有独立值观测，应用/服务正常退出 244.358s、端口关闭。分享接收 eb5019e 的双平台原生/完整后端 CI 已全部通过。审计界面、扩展 AI/照片/Live Photo、G10/G11 继续。

2026-11-27（UTC）：设置 95b8554 后端五项及 Xcode 27 CI 通过，macOS 26 在最后受限 Workspace 登录收到 429；原始失败未抹除。已修正[原生夹具限流身份隔离](NATIVE-FIXTURE-PEER-BUDGET.md)，同夹具仍严格触发 30/min，其他夹具预算独立，不改变生产阈值/窗口或清空计数。原安全断言和新真实 TLS 限额回归通过（5.099s），完整原生 race 143.183s 通过。App/Core 未变，精确新 CI 另核对；审计、扩展 AI、G10/G11 继续。

2026-11-27（UTC）：前批 8236cee 的双平台原生与完整后端 CI 已全通过。G09 [原生操作审计](MACOS-AUDIT.md)现已接入本人/管理员范围、条件筛选、ID 上界双向分页和有界 CSV 校验保存；真实三角色和双账户 GUI 通过，初次 55/插入后仍 55/刷新 56、全部 61、failed 11 及本人 56/普通 4 行 CSV 均与独立观测一致。普通 Swift 104 注册/78 实际/26 跳过、专项 race 15.277s、双架构 Release/签名通过，完整最终回归另记 TESTING。界面说明截断、最小窗口/辅助功能及资源压力仍留 G10，扩展 AI/照片/Live Photo 和完整 G10/G11 继续，未读取延后 Review、未合并 PR。

2026-11-27（UTC）照片批次：[原生照片与 Live Photo](MACOS-PHOTOS.md)已接入有界分类分页/缩略图、固定版本预览、原生关联/解绑和真实 PHLivePhotoView 播放。113 注册/86 实际/27 跳过 Swift（0.161s）、完整真实原生 race 161.352s、Go 全量检查/单元 race、八目标构建、Universal Release/签名通过。首轮 GUI 裁剪失败保留；修正视口后最终两账户实际预览、绑定/播放/解绑、只读拒绝、撤权/筛选和深浅色通过，服务正常退出 356.537s，源文件与私有缓存核对。前批 fdff5b1 审计的双平台原生/完整后端 CI 已全部通过。本批精确 CI 另核对，扩展 AI、文件体验完整核对及所有 G10/G11 继续，延后 Review 未读取、PR 未合并。

2026-11-28（UTC）[独立自然照片与视觉诊断](AI-NATURAL-PHOTOS.md)：六个独立来源、七上传/16固定查询，显式2b-instruct实际worker/向量/搜索通过（318.25s/包321.000s），两组R@5/MRR=1、四负例为空，七项权限/日历/重建/降级边界通过。七条尾部误匹配明确保留；新包票据OCR/EXIF/语义回归30.31s/包33.525s通过。旧2B首轮未完成输出、原始诊断和默认4B兼容问题保留，新增输出上限/无效结果稳定码及原生提示，不以模型HTTP200冒充成功。照片886a0ee的双平台原生/全部后端CI已核实通过；本批CI按新SHA另核对。整个Goal、G10/G11与延后Review约束不变。

2026-11-30：G10 [基础模型版本迁移](MODEL-MIGRATIONS.md)新增绑定目标的版本2计划、固定SQL执行、逐步账本及新审查断点恢复；生产入口不再AutoMigrate，参考初始化器仅在integration构建内。21项真实MySQL专项21.05s/包23.741s通过，包含实际SIGKILL、历史转换事务回滚、错误账本/计划/目标拒绝、两代冻结旧结构及正式CLI/文件API；595项指纹前后相同。此前fc4f3eb全部CI已核实，当前实际旧二进制与新CI单独核对。完整G10/G11、生产副本/凭据、剩余故障和资源矩阵继续；未读取延后Review、未合并PR。


2026-12-03（UTC）：[普通文件列表分页](FILE-LISTING-PAGES.md)已接入服务端全目录筛选/排序与原生增量加载，真实127个API目录TLS/Core联调和全量387项后端回归通过（528.786s），619项源码/运行时指纹相同。普通Swift118注册/89实际/29跳过、双架构Release/严格签名/harness和归档七类拒绝通过。GUI因cgWindowNotFound且用户目前不能保持桌面可见而待补，独立夹具已停止；新CI单独核对。搜索OFFSET/规模、其他G10及全部G11继续，延后Review未读、PR未合并。


2026-12-03（UTC）：[SQL错误日志](SQL-LOG-PRIVACY.md)已实际复现参数化仍通过驱动Message回显绑定值，改为固定JSON保留代码/耗时/行数；Go全单元race/vet/build/模块校验及388项完整回归通过（511.024s），622项指纹一致。d34bfa5的12项PR CI含Xcode26/27 Release/归档均通过，但同head push遥测测试把网络进度误当持久检查点而失败，原失败保留；[独立关口与明确持久等待](NATIVE-TELEMETRY-CHECKPOINT.md)修复后3轮专项及完整11项原生联调通过（158.866s），产品源码未因该测试修复改变。新CI独立核对；GUI按用户要求待桌面可用，G10/G11继续，延后Review未读、PR未合并。


2026-12-03（UTC）：新增[管理员运行指标与只读监控告警](RUNTIME-METRICS.md)：固定规模HTTP计数/耗时桶、Go运行时和SQL/Redis池统计，RequireAdmin与认证前500ms预算；真实授权/撤权/隐私/SQL池等待用例通过。实际监控命令在一次性TLS服务上验证依赖故障与池压力的连续告警/恢复、不可信TLS/重定向拒绝及真实堆阈值。Go并发/panic/流中止、Python文件/协议与发布保护通过；完整回归/网络/实际发布与新CI独立核对，不以旧head成功代替。本批不操作生产库/服务，GUI按用户要求延后，整个G10/G11继续。


2026-12-03（UTC）：[目录复制执行与分页 GUI](COPY-EXECUTION.md)复用锁定树和每批256项命名空间锁，274节点实际SQL由1406降至587、子项读取281降至8；完整race回归407通过/3既有跳过（603.175s）。首轮10分钟总超时和一次SwiftUI编译失败均保留；macOS外层容量对齐15分钟，业务期限/断言不变。用户解锁后的最终GUI验证逐字筛选持续聚焦、旧选择清理、100→132增量加载和照片50/50/27、候选50/5；后者合成MOV不证明播放。Universal Release/严格签名/实际归档及七类拒绝通过，私有服务正常关闭。父提交f99de4d全部12项PR原始日志和两条push工作流成功，新提交CI另核对。FILE-009剩余扫描/索引和逐节点成本、其他G10及全部G11继续，延后Review未读、PR未合并。


2026-12-03（UTC）：[文件、版本与上传记录数量配额](METADATA-QUOTAS.md)增加四种按用户的有限默认/管理员CAS策略，覆盖目录/空间根/复制/完成/版本及取消记录，空文件和历史/暂停不能绕过。跨账户任务同时计入发起者与目标所有者；插入后数量锁使取消可绕过迟到初始化的账本锁，原围栏测试不变。首轮416通过/1失败的632.452s保留，修复后完整418通过/3既有跳过（611.782s）；后续限额响应头与客户端提示已再过专项及完整原生12项（192.095s）。Swift126注册/96实际/30跳过、双架构Release/签名/harness/归档七类拒绝和最终GUI上限1保留4项/拒绝新增、上调后5项通过。最终626项范围输入一致，新CI另核对；父442b4e9的12项PR及两条push全成功。审计/命名空间与其他历史治理、聚合IO、G10其他项及全部G11仍开放，延后Review未读、PR未合并。
