# 测试执行

父提交2b7423b的12项PR原始日志及两条push工作流全部成功：Linux完整410项零跳过/失败634.180s，网络98.595s、AI50项123.651s；双平台原生/Release及全部专项通过，见[收据](VERIFICATION-IO-CI-20261203.json)。新增DMG按后续精确提交独立验收。

2026-12-03（UTC）：[macOS安装镜像](MACOS-DMG.md)新增实际只读DMG校验、挂载App与私有Applications复制的完整清单/严格签名核对，五项拒绝/未挂载设备清理通过。首轮macOS27弃用警告污染plist失败已保留，stdout/stderr分离后真实复验通过。macOS26/27 CI接入同一实际镜像测试，新提交单独验收；没有启动正式入口、替换真实Applications、访问会话钥匙串或进行Apple公证。G10/G11继续，指定Review未读、PR未合并。

2026-12-03（UTC）：数量配额提交 `c00f291` 的全部12项PR原始日志及两条push工作流核实成功，Linux完整406项零跳过/失败（620.999s）、网络2项98.829s、AI50项零跳过121.203s；双平台原生/Release/实际归档和专项恢复通过，见[收据](METADATA-QUOTAS-CI-20261203.json)。后续[共享校验I/O准入](VERIFICATION-IO.md)已先复现缺口，新增四项真实TLS回归及相关单元race通过；最终完整race回归422项通过/3项既有跳过（613.964s），629项范围输入一致；Go全单元race/tagged-vet/build及仓库检查通过，本机darwin/arm64实际发布包/CLI已通过，443项Go/模块/迁移选集匹配；新源码提交后单独核验CI，不以父提交CI代替。G10/G11继续，指定正式Review未读、PR未合并。

2026-12-02 G10目录树：[同一真实273目录场景](BATCHED-TREE-READS.md)子项SELECT由546降为6，首轮跨进程0计数无效已分开保留。七项专项含缺失根/错误父子/10001节点拒绝、权限/循环/深度/并发通过；Go全单元race/vet/build及完整普通integration标签回归381项顶层通过、三项模型/GiB/人工GUI opt-in跳过，包495.894s，608项指纹相同。新CI独立核实，不关闭普通列表分页与搜索规模。

2026-12-02 G10日志：[真实TLS泄漏与404字节误计](HTTP-ACCESS-LOGS.md)先复现后修复；六请求状态/模板/UTC/字节、Go全单元race/vet/build通过，实际Agent/FRP/运维/分享审计/Swift回归66项通过、三项opt-in跳过（217.511s），607项指纹一致。本批新CI另核对；前批旧JWT执行停用4794da8的[12项CI原始日志](FRP-LEGACY-CI-20261202.json)全通过。

2026-12-02 G10：[旧FRP执行身份收口](FRP-LEGACY-RETIREMENT.md)新增真实TLS用户JWT三接口拒绝及历史保留复现；先失败后修复，专项11.391s、52项Agent/FRP扩展45.349s、全单元race/vet/build通过。完整普通回归379项通过/三项opt-in跳过（512.457s），605项指纹一致；新CI见[本批账本](FRP-LEGACY-RETIREMENT-20261202.json)。另已核实892e3b5的12项CI及[直接运行CI发布包的旧版升级恢复](BACKEND-CI-ARTIFACT-20261202.json)。

从仓库根目录运行：

```sh
python3 scripts/check-repository.py
cd cloudnest_go
make check
make test
make integration
make vuln
```

`make integration` 需要 Docker，创建独立 MySQL 8.0 与 Redis 7.4 容器，使用随机本机端口、测试专用库和账号；不读取 `.env`，不挂载任何既有数据目录。退出时仅删除此次创建的容器及其匿名卷。测试中的文件位于 Go 的临时目录。脚本不会执行生产迁移、清库或启动生产服务器。

集成测试使用 `integration` build tag。直接运行时必须通过测试专用环境变量，并检查 loopback、数据库名、账号和 disposable 标记；推荐始终使用脚本，禁止把已有数据库地址传入。测试失败返回非零；没有 Docker/依赖就标记未运行，不能算通过。

单元测试覆盖 JWT 签名/过期和路径权限匹配；API 集成测试使用真实 MySQL/Redis/文件系统，覆盖登录、未认证/管理员拒绝、目录创建、分片上传、字节一致下载、跨用户隔离、分享撤销、回收站恢复、注销。

G01 追加认证配置、缺失身份声明、历史密码拒绝、注销失败传播、首次管理员引导、版本来源授权与并发冲突、即时账户/角色/路径权限撤销、连接不建表测试。PR #2 审查回归另覆盖受限业务权限下的个人会话操作、同一时刻随机 JTI、真实多会话独立注销、57 组 iOS API 路由/授权契约及常用 API/登录 DTO 兼容性；登录限流进一步覆盖多实例并发额度、转发头伪造、Redis 故障、错误请求计数及 TTL 恢复，密码恢复追加真实 CLI、全会话撤销、旧/延迟 Token、审计故障回滚、旧结构迁移及历史明文恢复；完整集成用例目前为 17 项。最新结果见 [G01 报告](G01-SECURITY.md)。测试中的空表管理员引导场景在已验证的 disposable 数据库事务内执行并回滚，不涉及现有项目数据库。

AI 自动分析是当前实现的后台副作用。集成测试只等待其终态，Ollama 地址故意指向不可用端口，不返回假模型结果，也不将 AI 任务“success”当作语义能力证明。AI 实测与 FRP 隧道实测见各后续阶段。

漏洞检查使用官方 [govulncheck](https://go.dev/doc/tutorial/govulncheck)，固定工具版本；其工具链需求与项目最低 Go 版本分开记录。工具下载失败、漏洞数据库不可达、发现可达漏洞分别记录，不能用忽略退出码制造成功。

iOS 只做历史基线：

```sh
xcodebuild -project cloudnest_ios/cloudnest_ios.xcodeproj \
  -scheme cloudnest_ios -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath /tmp/cloudnest-g00-ios-derived CODE_SIGNING_ALLOWED=NO build
```

当前所需 iOS 26.2 平台组件不可用；不得降低部署目标伪造通过。后续 macOS 工程使用独立构建/测试脚本。

G02 命名首批新增 7 项真实 API 回归，总计 24 项，覆盖根/共享目录、重名策略及字节保留、双实例并发、删除/创建竞争、复制子项权限/循环和非法/长名称。第二批新增 11 项，总计 35 项，覆盖递归 ZIP/批量下载/移动/永久删除的逐项授权、分享撤权/禁用和创建者身份、完整包失败语义、ZIP 名称和字节、审计回滚、循环/超深/重叠根及并发互相移动。另增 2 项只读命名审计回归，总计 37 项，验证实际 CLI、数据库排序规则、根/共享作用域、NULL 标量、无写入以及示例截断时保留完整总数。约束迁移再增 11 项，总计 48 项，覆盖直接 SQL 并发/非法元数据、API 409 回滚、历史冲突拒绝、迁移重试/中断/并发、结构漂移/部分对象拒绝、实际 CLI、旧库启动、原子 DDL 失败及 binary 排序规则。默认 API 夹具安装最终约束，仅历史异常测试在已验证的临时库内显式移除/恢复。详情与未完成范围见 [G02 报告](G02-FILE-CONSISTENCY.md)。

对象/版本整改新增 13 项，总计 61 项；覆盖真实并发同任务完成及跨用户哈希冲突、初始/复制/旧快照引用、历史下载/恢复 ACL/字节/并发、损坏对象修复、审计故障回滚、旧结构显式迁移及旧版本任意引用的来源隔离。首次去重夹具清理过早产生的测试自身 race 已修正并单独重跑，不作为产品 race 证据。完整范围及限制见 [对象与版本报告](BLOB-VERSION-CONSISTENCY.md)。

存储引用保留追加 11 项，总计 **72 项**。2026-10-22 完整 disposable MySQL/Redis/API 回归在 race 开启下通过（61.243s）；go mod verify、make check（vet/build）、make test（race 单元）及仓库检查通过。新增覆盖全部持久引用统计、回收站/未知旧版本保留、直接 SQL 与并发父子引用保护、实际审计/迁移 CLI、101+1 条悬空引用与无历史改写、跨表中断/ledger 间隙/并发/取消、审计后坏行的原子 DDL 失败及结构/额外外键/关闭检查拒绝；详见 [存储引用迁移](STORAGE-REFERENCE-MIGRATION.md)。首两轮定向测试的夹具失败与修正已记录，最终完整回归包含其修复。PR/push CI 按最终提交 SHA 单独核验。读取租约、对象状态和物理 GC 没有因此完成。

读取租约追加 11 项，总计 **83 项**；2026-10-22 最新完整 disposable 回归在 race 开启下通过（71.372s）。覆盖独立/复用 token、路径修复期间固定读取路径、RESTRICT 保留、超原 TTL 续租/取消/过期不复活、失去租约截断输出、首次 503、普通/Range/历史/目录/批量/公开包、真实单连接池、前台 AI、独立后台分析、显式升级/漂移/清理失败、默认 404 及无读取接口。完整用例还覆盖新对象/版本/名称/认证约束的既有回归。go mod verify、make check、make test 及仓库检查通过。定向夹具路由错误与 Gin 404 生命周期修复、单连接池调整分别保留记录；最终完整回归已包含最终修复，详见 [读取租约](STORAGE-READ-LEASES.md)。当前提交的远端构建/测试/漏洞扫描另按 SHA 核验。

显式托管/GC 追加 16 项，总计 **99 项**。2026-10-22 最终完整 disposable MySQL/Redis/文件系统/API 回归 race 通过（89.544s），go mod verify、make check（vet/build）、make test（race 单元）、仓库和 diff 检查通过。覆盖固定两段宽限期、全引用/活动读者保留、隔离恢复、审计/最终 FK 回滚、unlink 与完成记录间恢复、同哈希新发布、旧修复路径保留、双硬链接/冲突目标、损坏/越界/符号链接/可写根拒绝、并发操作者、256 条过期清理、真实 CLI 和不认领旧结构；还核对完整元数据可见性，实际未知/级联/未约束入边、真实触发器和隐藏触发器的低权限账号都拒绝。早期正常权限定向用例通过后，新增权限预检曾误拒夹具库级授权，修正授权模式核对后最终 99 项全部重跑通过，未把早期结果当作最终证明。临时 MySQL 的 PROCESS/触发器配置仅用于这些隔离测试。真实断电、生产备份恢复及未登记候选对账不在这 99 项证明内，见 [GC 报告](STORAGE-GC.md)。最终 SHA 的 PR/push CI 另行核验。

容量账本/预留追加 17 项，总计 **116 项**；2026-10-22 完整 disposable MySQL/Redis/文件系统/API 回归在 race 开启下通过（111.682s），最终 17 项额度定向再次通过（14.135s）。覆盖 12 并发预留、缓存不可作为权威、固定参数/目录/旧任务、核销/复制/版本/回收站、共享写入的所有者计量、额度降低/到期/发布中到期、取消与完成竞争、审计回滚、未知历史不泄露/错误目录指针复制拒绝、计量异常不能变零/仍可取消、默认配置优先级/非法配置、配置锁大小写别名及显式升级。go mod verify、make check、make test 通过，最终 SHA 的远端 CI 单独核验。首轮既有回归的两处夹具适配和版本 handler 的 500/507 传播修复详见 [额度报告](STORAGE-QUOTA.md)，未将失败计入通过。临时磁盘预算、分片稳定写/清理、空文件和大文件不在本批证明内。

G03 完成回执新增 8 项，总计 **124 项**；完整 disposable MySQL/Redis/文件系统/API 回归 race 通过（123.616s），go mod verify、make check、make test 通过。覆盖真实 TCP 提交后响应丢失、重建服务容器/过期/配置变化下复用、身份与固定目录、当前文件改动/永久删除不复活、不授予来源能力、回执与发布/计量/审计回滚、旧结构显式升级/漂移/损坏拒绝、分片元数据及物理清理并发窗口；既有候选竞争仍验证只发布一次和字节可下载，改为要求两次相同成功回执。首轮夹具编译错误及永久删除后实际 403/假设 404 的失败保留在 [G03 报告](G03-TRANSFER.md)，最终完整回归已包含修正。尚未实测断电/杀进程、稳定分片、临时空间预算及大文件；远端 CI 按本批最终 SHA 核验。

G03 不可变分片/入口预算新增 16 项，总计 **140 项**；2026-10-23 最终完整 disposable MySQL/Redis/文件系统/API 回归 race 通过（144.943s）。覆盖同/异内容并发、失败重试不删原片、精确末片和清单哈希、篡改/越界/符号链接、元数据回滚、旧结构不认领/回执兼容、JSON/声明/有无 Content-Length 的元信息预算、共享/过期/全局准入、实际 Redis 脚本 ACL 拒绝、真实 TCP 正常 Content-Length/chunked 上传、慢体与错误请求快速结束、可取消限速和晚到写入与取消/完成竞争。前轮截断体 500 已修成 400；首轮完整回归 169.533s 的唯一失败为大头部夹具少了 multipart 换行，已纠正并通过真实 chunked TCP 定向及最终完整重跑。内存 Recorder 的期限适配不用于真实 TCP 路径。go mod verify、make check、make test 通过；远端结果按最终 SHA 核验。完整协议/未做项见 [不可变分片报告](STABLE-CHUNKS.md)，不把入口并发预算当作持久磁盘容量或断电恢复证明。

G03 持久上传临时登记/预算追加 **22 项**，总计 **162 项**；2026-10-23 最终完整 disposable MySQL/Redis/文件系统/API 回归开启 race 通过（256.612s）。本批含真实 20 秒租约续约并越过原期限、持锁子进程 SIGKILL、实际 Go 服务 SIGTERM 中断未完成 HTTP body、并发容量/合并额度、取消/过期回收、半登记/替换 inode/未知别名保留、删除意图与 unlink 后审计失败恢复、分批 64+6/未知文件保留、真实 statfs 余量、策略/错卷/错误数据库拒绝、真实及隐藏触发器拒绝、显式旧结构升级、实际维护 CLI 和预创建失败后重试。完整边界/失败记录见 [临时对象报告](TRANSFER-REGISTRY.md)。此前 159 项完整运行因两个错误状态码差异失败，修正后定向又暴露旧夹具重建 inode 的成功假设，现改为恢复已登记的原 inode，最终 162 项包含所有修正；未放宽身份验证。

go mod verify、make check（vet/build）、make test（race 单元）、仓库/diff 检查通过；后端 darwin/linux × amd64/arm64 四种目标均交叉构建通过，不代表 macOS GUI 构建或真机验收。集成测试超时从 3 分钟调为 5 分钟，以容纳真实续约等待和新增回归，仍保留 race 和全部用例；最终本地运行同时进行交叉构建，耗时不是性能基准。远端 CI 按本批最终 SHA 单独核验。ZIP/缓存预算、暂停继续、空文件、下载恢复/速率策略、HTTP2、大文件/内存、主机断电和生产副本升级恢复未完成；测试只使用新建测试容器/临时目录和本次创建的子进程。

G03 不可提高的速率/高峰/Range 策略追加 **10 项**，总计 **172 项**；2026-10-23 完整 disposable MySQL/Redis/文件系统/API 回归开启 race 通过（233.478s）。覆盖实际上传和普通/Range 下载的高 query 绕过、个人关闭不覆盖全局高峰、六类下载坏策略拒绝、无效/重复参数不创建候选、数据库读取错误拒绝、真实 HTTP 写入失败截断/无错误 JSON/租约释放、个人窗口事务回滚、管理员并发更新下的一致策略，以及 suffix/multipart/If-Range/416/304。修改前同两项 API 复现测试实际失败：64 KiB 上传约 146 ms、32 KiB 普通/Range 约 10/22 ms；修复后约 1 秒/0.5 秒且字节正确。没有将修复前失败计为通过，小负载速率不当作性能基准。

make check（vet/build）、make test（race 单元）、go mod verify、仓库/diff 检查和后端 darwin/linux × amd64/arm64 交叉构建通过。完整回归运行期间另补齐配置键大小写/空白别名归一化与歧义拒绝，并单独通过 service/handler/middleware 的 race 单元，避免键别名被错当成未配置；最终提交的全量 CI 再按精确 SHA 核验。协议、兼容性和未完成的聚合带宽/慢下载/HTTP2 等范围见 [速率报告](TRANSFER-RATE-POLICY.md)。

G03 零字节上传追加 **12 项**，总计 **184 项**；2026-10-23 最终完整 disposable MySQL/Redis/文件系统/API 回归开启 race 通过（236.112s）。覆盖明确 0 与缺少/null/负数 size、零分片声明与拒绝空分片、实际空文件/空 SHA-256/Content-Length: 0、逻辑满额允许真实零字节但不允许额外字节、最少 1 字节临时登记及 507、八请求竞争只发布一次、所有者/固定参数/目录/进度/改名回执、发布审计回滚、跨用户去重/删除后一方仍可下载、历史恢复/复制/分享、取消/过期/旧协议及畸形零任务拒绝、未知分片行/外部路径保留，以及坏配额/临时策略拒绝。

修改前正确编译的端到端测试实际得到初始化 400；最初夹具曾引用不存在的 StorageOverview.AccountingValid 而编译失败，后改查实际账本。首轮十一项扩展运行的唯一失败为改名夹具使用 POST/filename，改为既有 PUT/name 后加入策略故障用例并完整重跑十二项及全部 184 项；未修改产品路由/DTO 迎合测试。make check、make test（race）、go mod verify、仓库/diff 检查和后端 darwin/linux × amd64/arm64 交叉构建通过；最终提交 CI 按精确 SHA 核验。没有新增数据库列，没有操作生产数据；旧实例/回滚边界与仍未建立的数量配额见 [空文件报告](EMPTY-UPLOADS.md)。

G03 暂停/继续与代次隔离追加 **12 项**，总计 **196 项**；2026-10-23 最终完整 disposable MySQL/Redis/文件系统/API 回归开启 race 通过（270.415s）。覆盖确认分片/预留/期限/进度保留、幂等与过时控制命令/边界输入/所有者、跨容器快速暂停恢复的旧写入拒绝、旧预检及 ready 合并不能发布、审计回滚、暂停额度/到期/取消/零任务、目录撤权/显式业务权限、持锁回收与暂停检查点保留、显式代次迁移和类型漂移、真实 TCP 本地与跨容器 body 中断（后者约 20 秒）、HTTP ready 发布中暂停返回 409，以及 X-Upload-Epoch 防止晚解析/旧客户端请求隐式获得新代次。已完成回执仍允许无代次头确认，未控制的 epoch=0 上传兼容旧请求。

修复前真实 pause 为 404。初期有一处候选构造夹具漏新参数的编译失败；首轮扩展的 race 为测试移除 GORM 钩子与发布后的 AI goroutine 竞争，已将移除提前到最终发布前。真实 TCP 初轮把受控取消的元数据响应改成 503，已保留句柄取消原因，并限定仅无 Pin/无 Pin 错误的元数据响应可在请求取消后发送；持有/失效/失败读取保护不放宽。相关定向读取/TCP 回归通过后，先完成 195 项回归（281.995s），再补入口头代次并完整重跑最终 196 项。最终没有数据竞争或失败。

make check、make test（race 单元）、go mod verify、仓库/diff 检查及后端 darwin/linux × amd64/arm64 交叉构建通过。集成总期限从五分钟改为六分钟：既有完整运行接近五分钟，新增跨容器真实续约等待；保留全部用例、race 和各操作原有期限，耗时不作为吞吐基准。最终提交 CI 按精确 SHA 核验。两列须显式 migrate 且停旧实例，尚未操作真实库；客户端 UI、下载恢复/强校验及大文件等未完成范围见 [上传控制](UPLOAD-CONTROL.md)。

G03 下载身份与一致出口追加 **10 项**，总计 **206 项**；2026-10-23 最终完整 disposable MySQL/Redis/文件系统/API 回归开启 race 通过（278.936s），专项 10 项通过（15.153s）。覆盖强 ETag/完整 Repr-Digest、同秒日期 If-Range 回退、强/弱/尾随/旧标签、If-Match/If-None-Match/416、历史/分享/ZIP/批量、损坏条件请求拒绝、视频/PDF/Office/文本限速、并发缩略图原子发布与源切换、撤权/禁用、真实 TCP 中断后匹配表示重组、multipart 和空内容替换。修改前两项真实复现分别因无身份头和日期续传返回新内容尾部 206 失败；修复后通过。初期 unused mime 编译失败已移除；定向回归纠正错误头清理以保留标准 416 Content-Range，并在前置错误删除旧 Content-Length，未降低产品断言。

make check（vet/build）、make test（race 单元）、go mod verify、仓库/diff 检查及后端 darwin/linux × amd64/arm64 交叉构建通过。FD 路径替换与错误头清理单元通过；完整集成结束后追加的旧 MD5 拒绝/文件不改写单元另行通过 blob/handler race。产品源码与完整 206 项运行相同，最终精确提交另核验 CI。保持六分钟集成期限、全部用例和 race；没有把运行时间当性能基准。每次整文件预校验、图片解码、客户端持久化续传、缓存/ZIP预算及其他未验收范围见 DOWNLOAD-INTEGRITY。

G03 ZIP 源校验与共享临时预算追加 **13 项**，最终总计 **219 项**；2026-10-24 完整 disposable MySQL/Redis/文件系统/API 回归开启 **race 通过（308.177s）**。覆盖实际损坏源/额度仅 1 字节的原失败复现、普通/公开/批量内嵌结构、无虚构上传任务/无额外内层临时包、跨 Manager 并发增长、共享准入及上传共用额度、过期 FD 保留/关闭后回收、真实 20 秒续约、路径替换不重开及保留、unlink 后 done 审计故障恢复、公开/批量损坏源不返回成功、实际 TCP 断开后释放归档/源租约、增长失败先于 IO、完整 JSON 及尾随输入限制、过期不扩容/不封存和封存 FD 破坏拒绝；批量业务审计保留。

修改前两项 API 都返回 200，修复后分别拒绝完整性 409/临时空间 507。首轮扩展有一处登记行统计未按当前 fixture 用户限定，误纳入之前用例，已修正并重跑，产品断言没有放宽；首轮完整 218 项通过（314.622s），补充业务审计与过期/坏 FD 边界后再审查发现 JSON 首值后未检查输入结束。为纳入该修复主动终止一次中间运行（不计通过），定向尾随空白/第二值回归通过，再完整重跑最终 219 项；最终无失败或数据竞争。

最终源码 make check（vet/build）、make test（race 单元）、go mod verify、仓库/diff 检查，以及后端 darwin/linux × amd64/arm64 四目标交叉构建通过。保持六分钟集成期限和所有用例/race，不将耗时作为性能指标。测试仅使用本次新建容器、临时目录、测试自己的网络连接与子进程；没有操作生产/历史数据。归档 SIGKILL/断电、本机恢复、大文件/峰值内存/吞吐/HTTP2、缓存/数量预算、客户端持久化等未验收范围见 [归档协议](ARCHIVE-TRANSFERS.md)。最终远端 CI 以本批精确提交核验。

G03 缩略图解码资源边界追加 **5 项**集成回归，2026-10-24 最终完整 **224 项 race 通过（321.014s）**。真实 MySQL/Redis/文件系统/API 覆盖超限 PNG 配置在像素解码前拒绝、坏 PNG/JPEG/GIF 编码 422/未知格式 415、正常三格式实际 JPEG 输出尺寸/摘要/304、跨用户先拒绝访问、旧缓存不绕过输入上限，以及实际 64 MiB + 1 字节稀疏源返回 413 且保留。既有并发缩略图发布/同秒源版本切换、上传恢复、迁移、租约与归档回归全部保留。定向四项新测试加原缩略图测试通过（8.998s），后补编码体积用例单独通过（3.167s），最终全量包含五项及后续头读取健壮性修正。

修复前有效但超限 PNG 头的真实 API 复现返回通用 500，未声明资源拒绝；修复后 413。没有构造巨幅像素数组来复现，未让服务尝试危险的大图分配。新增六项单元验证维度边界、估算内存/活动数/等待队列、取消/超时/释放、头读取与编码体积、取消不写缓存及解码后几何不一致；最终 make check（vet/build）、make test（race）、go mod verify、仓库/diff 检查和 Go 后端 darwin/linux × amd64/arm64 四目标交叉构建通过。没有新增依赖/数据库列，也未改冻结的 iOS 工程。

六分钟集成期限、全部既有测试及 race 保留，最终无失败/数据竞争。输入/准入边界不构成 RSS 硬上限或大图性能指标；解码取消是协作式，源预哈希聚合 IO、多副本预算、缓存磁盘容量/淘汰与崩溃对账仍待做。详见 [缩略图资源协议](THUMBNAIL-RESOURCES.md)。本批最终提交的远端 CI 单独核验。

G03 新缩略图缓存登记与生命周期追加 **13 项**，2026-10-24 最终完整 **237 项 race 回归通过（324.857s）**，无失败/数据竞争。最终缓存/缩略图/归档专项 **33 项通过（57.322s）**；覆盖 1 字节共享卷的真实绕过复现、跨 Manager 同键复用、实际 JPEG 字节持续计量、24 小时到期与 SH 读取锁、只淘汰空闲受控缓存、未登记旧文件保留、重复/遗弃/过期生成者、缓存本身坏摘要与路径替换、显式 cache_key/唯一索引升级检查、数量准入、ZIP/缩略图共享活动槽、发布审计失败回滚、unlink 后 done 审计失败的计量与恢复、真实 TCP 取消后释放读锁、单输出超限先于 IO/淘汰、缓存命中仍检查源 ACL/完整性，以及坏策略/root binding 不读不淘汰。

修复前，真实 API 在临时卷额度仅 1 字节时仍生成并返回 200 JPEG；修复后 507。首轮新增回归中有一处夹具以未规范化 t.TempDir 路径查询已规范化卷而未找到记录，改用真实路径；扩展运行又发现夹具按 64 像素输出估算的容量不足以单独容纳 96 像素输出，现明确留足单项空间并仍断言两个变体无法共存、读取中不可淘汰。产品资源/身份断言没有放宽。数量上限用 4096 个明确 blocked/不确定预留验证，它们不是成功生成的图片，也没有冒充 4096 张实际图片压力测试。

最终源码 make check（vet/build）、make test（race）、go mod verify、仓库/diff 检查及后端 darwin/linux × amd64/arm64 四目标交叉构建通过；完整回归保留原六分钟期限、全部旧用例和 race。新列/索引在隔离测试库显式迁移，未修改生产库、未合并 PR 或部署服务。缓存写进程 SIGKILL/断电、本机恢复、历史缓存人工接管、多副本 CPU/IO、大图/大文件吞吐/RSS、全业务元数据数量及客户端持久化恢复仍未验收，详见 [缓存协议](THUMBNAIL-CACHE.md)。最终提交 CI 按精确 SHA 另行核验。

G03 大文件验收新增独立 `integration,performance` 用例和 `scripts/test-transfer-performance.sh` / `make performance` 入口，复用隔离容器和数据库保护，单独 15 分钟期限；普通集成仍为 237 项、race、6 分钟。2026-10-24 在 Apple M1 / 16 GiB / Darwin arm64 / Go 1.26.10 上实际通过（用例 220.93s、包 222.782s）。16 个不同内容的 64 MiB 分片实际上传 1 GiB，半程 pause + SIGTERM 重启保留所有确认片/epoch，resume 后续传，完成回执复用；下载 200 在 64 MiB 取消，新的精确 If-Range 请求 206 接续，整体 SHA-256 一致。分片上传 105.124s / 9.741 MiB/s，complete 3.908s；下载 103.535s / 9.890 MiB/s，首次/接续首字节 0.559s / 0.578s；两次服务进程峰值 RSS 分别 30,785,536 / 30,851,072 字节。

被测服务是独立非 race 二进制，测试驱动启用 race，RSS 来自成功退出后的操作系统 Rusage；不包含驱动或 MySQL/Redis，也不代表全机页缓存占用。性能测试本机编译、vet、Linux amd64 测试二进制交叉编译、脚本语法/仓库/diff 检查通过；CI 新增只编译性能标签，实际 1 GiB 运行结果单独记录。产品源码与 ca4ba91 相同，已有 237 项本地完整回归仍适用，最终提交远端 CI 另核验。详见 [性能报告及原始 JSON](TRANSFER-PERFORMANCE.md)。仍未验收冷盘、多用户/多实例/聚合 IO、HTTP2、1 TiB 和生产客户端持久化恢复。

G03 下载阻塞写入治理追加两个独立 `integration,network` 测试函数（包含 HTTP/1.1 与真实 TLS HTTP/2 子例），本地通过 **106.183s**；TCP 停止读取时 handler 自行终止、租约释放、最终正文为截断原始前缀，拒绝以客户端自己的读取超时代替服务端断流；HTTP/2 单流超时后同一连接继续完成 Range。1 KiB/s 的健康 HTTP/2 下载持续 32.24s 并完整成功，证明没有引入 30 秒固定总时长。首轮网络运行 103.697s 通过，随后加强 TCP 断流断言、扩大读取缓冲并排除客户端超时，最终结果为上述 106.183s。修复前真实 HTTP/1.1 在停止接收后 45 秒仍未退出（用例失败），没有把连接主动关闭作为通过依据。

新增两项传输单元测试验证最后一段 Flush 错误穿过 Gin 仍被报告，以及真实 HTTP/2 已阻塞在 Write/Flush 后，服务端作用域取消一秒内终止 IO（独立十秒写入期限未耗尽）。源、租约、速率、下载和缩略图的 49 项专项回归通过（59.951s）。普通完整回归首轮为 236 通过 / 1 失败（337.196s），失败是既有空文件八请求竞争完成出现 503，而非被忽略的绿灯。

该失败定位到本机首次并发 openat(O_CREATE) 打开 `.transfer-admission-v1` 返回 ENOENT。原真实 API 用例重复 30 轮，7 轮失败；只操作新建临时目录的最小复现中，普通创建 4,800 次有 493 次失败，独占创建后仅打开现存文件同量运行零失败。产品现采用后者，保留已有 gate inode/内容和只读不创建约束；新增 64 × 16 并发打开者的 inode/权限测试及只读/既有内容测试。修复后原 API 用例连续 **30 轮通过（23.487s）**，仍仅允许 200/409 并检查单个文件/版本与无额外预留，未放宽为允许 503。临时诊断输出已移除，原用例只改为在失败时附带响应正文。

2026-10-24 最终 **237 项完整 race 回归通过（329.401s）**，无失败/数据竞争，六分钟期限不变。最终 make check/test、四目标 darwin/linux × amd64/arm64 后端构建、模块校验和仓库/diff 检查通过。CI 新增执行独立网络入口（三分钟），它不替代普通回归；生产源码未新增 schema/依赖/TLS 部署开关。写入期限不约束源预哈希/磁盘 IO/数据库总耗时，聚合公平性、多流压力、生产客户端恢复等仍未验收，见 DOWNLOAD-WRITE-BOUNDS。最终精确提交的 CI 与后续 1 GiB 复测单独核验。

写入期限与卷初始化修复的产品提交 b8cdfd2 随后独立完成 1 GiB 复测（2026-10-24；用例 219.79s / 包 221.774s）：上传 104.949s / 9.757 MiB/s，complete 4.344s；下载 103.575s / 9.887 MiB/s，初始/Range 首字节 0.570/0.610s；两次服务进程峰值 RSS 30,064,640 / 30,539,776 字节。半程暂停/重启续传、完成回执、实际连接取消后的 206 接续与完整 SHA-256 全部通过，见 TRANSFER-PERFORMANCE 和对应原始 JSON；不把单次本机结果外推多用户或生产性能。

2026-10-25 首次远端 Linux 网络专项揭示夹具的跨平台问题：服务端 handler 已按期限退出、租约已释放，但测试将客户端 SO_RCVBUF 缩至 1 KiB，使 Linux 内核排队数据在关闭后仍缓慢排出，最终命中测试客户端自己的读取期限。该次 PR/push CI 网络项失败，普通 237 项和漏洞检查通过；没有将失败标为产品验收成功。夹具现改为限制测试服务端 SO_SNDBUF（16 KiB），保留客户端正常接收窗口，继续用真实 TCP、默认 30 秒写入期限、租约计数、完整截断前缀和“读取错误不能是客户端 timeout”断言。产品代码未改变。修正后 macOS 独立网络 race 测试两项通过（104.087s）；另以交叉编译的非 race Linux arm64 测试二进制，在新建 MySQL/Redis 共享网络命名空间和 Alpine 容器内实际执行两项，同样通过。Linux 预检没有冒充 race 验收；最终 GitHub Linux race 网络项按新提交重新核验。

## G04 持久索引任务检查点（2026-10-26）

- 新增上传与 outbox 原子提交、并发领取、崩溃重领、旧 token/代次隔离、退避/尝试上限、结果回滚/当前源检查、只读 schema 校验、SKIP LOCKED 与发布末尾过期测试。
- worker 执行器具有独立 blob Scope、任务续约、三分钟处理期限与停止清理；原后台分析租约测试移接真实队列 worker，仍验证上传 HTTP 完成后物理读保护、失败诊断与租约释放。新增取消 worker 的真实读取/重排队测试；没有删除原保护要求。
- 首批队列 8 项 race 专项通过（10.014s）；加入 worker 后的 11 项专项通过（11.988s）。这些只证明调度/隔离/生命周期，不证明已完成模型索引或检索。
- 中间完整运行曾编译失败：旧 `read_lease_test.go` 仍向已经移除的 `FileHandler.HTTPClient` 注入后台 transport。改为在新 worker processor 边界注入失败，保留实际 blob Pin/完整字节校验与释放断言。失败日志 `/tmp/cloudnest-ai-queue-full.log`；没有降低原安全断言。
- 最终 `make check`（vet/build）、`make test`（race 单元）通过，见 `/tmp/cloudnest-ai-queue-worker-unit.log`。最终完整 **248 项 race 集成全部通过（335.569s）**，保留六分钟期限，见 `/tmp/cloudnest-ai-queue-full-final.log`；无 FAIL 或 DATA RACE。模块完整性和仓库/diff 检查通过。
- 新队列表仅在隔离容器显式 migrate；没有修改生产库或删除历史 AI 数据。在当时 4c9c6d6 检查点，服务未接入真实 processor，新任务保持 queued；后续文本接入见下节。

## G04 实际文本处理与 embedding（2026-10-26）

- `make ai-model` / `scripts/test-ai-index-model.sh`：需要本机 127.0.0.1:11434 的 Ollama 与 qwen3-embedding:0.6b，明确设置合成文本模型测试开关。脚本仍通过原一次性 MySQL/Redis 守卫；不读取生产 `.env`，不发送真实用户文件。CI 只编译 aimodel 标签，不声称运行真实模型。
- 新文本单元测试检查 UTF-8/源位置/重叠、体积/取消/不支持格式、专用 embedding 请求、拒绝自动截断、响应维度/数值/数量/模型校验、响应体上限、拒绝重定向及 digest。协议测试中的合成向量不作为模型能力证据。`go test -race ./internal/aiindex` 通过（1.680s）。
- 正常 MySQL 专项包含模型端点不可达时持久 retry 且零结果、格式不支持/文本超限/实际磁盘损坏/非法 UTF-8 的独立诊断，连同队列和读取 scope 共 14 项顶层 race 测试通过（17.154s）。
- 第一轮真实本机模型 + 数据库链路通过（函数 4.89s / 包 6.925s），包括中文短文本、长文本多块、实际 1024 维向量内容/归一化/源位置、重建与永久删除。源码 `integration/ai_text_live_test.go` 保存输入与断言。
- 扩展到独立生产二进制的自动消费/SIGTERM 测试首次失败（包 5.066s）：Ollama 端点不可达。确认 curl connection refused、无 ollama serve 进程，且 embedding/视觉 manifest 引用文件完整后，重新启动本任务的 loopback Ollama。保留 `/tmp/cloudnest-ai-text-live-server.log`，没有把失败标为通过。
- 恢复后的真实模型 + 独立服务测试通过（函数 9.20s / 包 10.859s），见 `/tmp/cloudnest-ai-text-live-server-retry.log`。生产 server 无直接 Step 调用就消费了持久任务，并正常 SIGTERM 退出、释放读取租约。模型 digest `ac6da0dfba84a81fdbfbaf330198c33cd77c4cdfc53e8bc50eb581914a15621d`；迁移查询与迁移文档 cosine 0.769925、与海边描述文档 0.151140。它们是向量链路冒烟观测，不是完整检索 Recall/MRR。
- 当前源码 `make check/test` 通过，最终完整 **250 项普通 race 集成全部通过（354.027s）**，仍保留六分钟期限，无 FAIL/DATA RACE，见 `/tmp/cloudnest-ai-text-full.log`。aimodel 标签独立编译通过，仓库/diff 检查通过。前批 4c9c6d6 的 PR CI 40242563377 与 push CI 40242538550 已全部通过，不替代当前未提交代码的验证。
- PDF/Office/OCR/视觉、查询索引/混合检索/ACL/片段、历史与增量重建及完整效果评估尚未验收。此次新增 document/chunk 表仅在一次性库显式迁移，没有生产变更。

## G04 混合检索（2026-10-26 开发，2026-10-27 核对终态）

- `make ai-search` / `scripts/test-ai-search.sh` 新增独立三分钟 `integration,aisearch` 套件，CI 实际运行全部六项；原普通 250 项仍执行完整六分钟/race，没有移出或删除旧断言。新套件检查跨用户/共享/撤权、代次与源变更、返回前复核、尾部候选、窗口、时间过滤、请求边界及旧关键词接口。
- 单元覆盖中文/英文词法、Unicode 片段位置、日期边界、不能用上传时间冒充拍摄时间、坏向量、有限候选排序、最终权限复核。补充 `nl_plan.query` snake_case 序列化契约，匹配冻结客户端既有 DTO；当前 make check/test 通过，见 `/tmp/cloudnest-ai-hybrid-checks-final.log`。
- 中间编译曾因新增 handler 引用 contract 但漏 import 失败，已补齐；首次搜索专项中，重建词法夹具直接重复 INSERT document 导致主键冲突（6.435s 的失败日志 `/tmp/cloudnest-ai-hybrid-integration.log`）。修复夹具为同事务替换旧文档/块，生产 processor 原本即支持替换，未降低断言；修复后六项通过（9.551s），最终 DTO 契约修正后的六项再次通过（10.479s），见 `/tmp/cloudnest-ai-hybrid-wire-final.log`。
- 真实模型的语义检索、跨用户近似内容隔离、模型 digest 隔离和断开模型后的正文关键词降级通过，第一名 cosine=0.818942。单独加入检索后的真实模型套件两项通过（16.201s），见 `/tmp/cloudnest-ai-hybrid-live.log`；不把成功示例当作完整检索评估。
- 扩展到 10,000 个 1024 维实际向量的逻辑副本扫描后，真实模型三项全部通过（21.717s）：规模测试函数 8.76s，索引/独立生产服务 8.56s，实际混合检索 2.35s。向量数据 40,960,000 字节，单次 API handler 查询 1.510170792s，数据末尾的相关文件第一名。输入为两个真实 embedding 的重复逻辑副本，不是 10k 篇独立语料；未测并发、生产网络延迟或峰值 RSS。见 `/tmp/cloudnest-ai-hybrid-live-scale.log` 与 `ai_search_scale_test.go`。
- 普通完整 **250 项 race 集成通过（355.678s）**，无 FAIL/DATA RACE，见 `/tmp/cloudnest-ai-hybrid-full.log`。该运行启动后另补了 query DTO 的 JSON 命名；这项纯序列化修正由最终完整单元和六项搜索专项验证，未为它重跑全部传输测试。仓库/diff 检查通过。前提交 1fe9edd 的远端 PR/push 构建和漏洞 CI 均通过，新提交需按精确 SHA 另行核验。
- 本机 qwen3-vl:4b 合成票据 OCR 预检通过（20.581s）；keep_alive=0，之后 /api/ps 确认 models=[]。图片索引尚未接入，证据在 `/tmp/cloudnest-vision-preflight/report.json`，不计入产品图像检索验收。
- 当前仍缺 PDF/Office/OCR/图片处理、拍摄时间索引、完整六类查询评估、增量/历史重建和查询状态 API；没有生产数据操作。


### G04 索引控制与历史重建（2026-10-27）

- 增加 GET /ai/index 游标历史列表、GET /ai/index/:id 诊断和 POST /ai/index/rebuild 所有者代次 CAS 批量重建，固定诊断字段、不暴露 worker 令牌。语义与错误契约见 AI-INDEX-CONTROL.md。
- `scripts/test-ai-search.sh` 现执行六项检索与五项控制专项，真实一次性 MySQL/Redis + race **11 项全部通过（12.838s）**，日志 `/tmp/cloudnest-ai-control-integration.log`。包括历史 generation=0、单项共享读/不可调度、撤权、整批授权/冲突回滚、八路并发只有一次 202/七次 409、审计失败回滚、源变更诊断与请求边界。
- `make -C cloudnest_go check test` 构建/vet/全部 race 单元通过，日志 `/tmp/cloudnest-ai-control-checks.log`；`go -C cloudnest_go test -tags=integration,aimodel,aisearch -run '^$' ./integration` 组合编译通过。此批仅增加控制 API，未重跑普通 250 项完整传输回归；前批完整结果 355.678s 仍为历史证据，不能当作本批重新执行。
- 已确认本机 Ollama /api/version=0.31.1 后，执行 `scripts/test-ai-index-model.sh -run '^TestAITextLiveOllamaPublishesRecoverableChunkVectors$'`，**通过（函数 10.68s / 包 16.700s）**。原直接 queue.Enqueue/Step 重建改为公开状态 API → 202 重建 → 独立生产 server 真实 embedding → 状态 done/generation=2/indexed_current=true，并保留后续上传自动索引、SIGTERM、永久删除与长文片段检查。日志 `/tmp/cloudnest-ai-control-live.log`。本次只运行此一项真实模型测试，未重跑前批 10k 扫描与混合检索模型测试。
- 本批未修改生产数据库、未部署/合并，格式提取、图片和完整效果评估仍未完成。混合检索提交 d469647 已推送 PR #5，新提交需另查精确 SHA CI。


### G04 文件变更增量索引（2026-10-27）

- 文件版本写入/历史版本恢复、递归复制出的每个普通文件、回收恢复、改变扩展名都在元数据事务内入队。入队失败回滚整笔文件修改；搜索期间旧正文不可作为当前代次返回；同后缀改名与移动无需重算正文，目录不排队。
- 首轮检索/控制/增量 15 项 race 专项通过（18.177s），日志 `/tmp/cloudnest-ai-incremental-special.log`。随后补充未知超长后缀 file_type 不截断/不溢出处理及断言，最终 15 项通过 **20.437s**，日志 `/tmp/cloudnest-ai-incremental-special-final.log`。没有删除旧断言或把服务错误列为正常成功；故障注入用例明确要求文件及任务均回滚。
- 真实模型 `scripts/test-ai-index-model.sh -run '^TestAITextLiveIncrementalFileChangesRebuildActualVectors$'` 通过（函数 **4.49s / 包 6.358s**），日志 `/tmp/cloudnest-ai-incremental-live.log`。真实公开 API 版本替换、历史恢复、复制、回收恢复均自动生成新任务并生成对应原文的实际 1024 维向量；改为 .bin 明确 failed/unsupported_type，再改 .md 自动恢复处理，最终第六代 done/current。仅该项实测，不冒充重跑四项模型套件/完整质量评估。
- 最终 `make -C cloudnest_go check test` 构建/vet/全部 race 单元通过，日志 `/tmp/cloudnest-ai-incremental-checks-final.log`；组合 integration,aimodel,aisearch 标签编译通过。本批改变文件事务入口，因此另外运行普通完整集成回归，结果在下条补记。
- d469647 的 PR/push CI 被后续 a0b943e 提交按工作流并发策略取消，不记为通过。a0b943e 已推送并更新 PR #5，增量提交需另行核验精确 SHA。

- 普通完整 `scripts/test-integration.sh` **250 项顶层测试全部 PASS（354.739s）**，exit 0，六分钟期限未改变，无 FAIL/DATA RACE。日志 `/tmp/cloudnest-ai-incremental-full.log`；该次构建包含最终长后缀生产代码，后加测试仅在 aisearch/aimodel 标签，不改变普通套件源码范围。


### G04 DOCX/XLSX/PPTX 解析与真实检索（2026-10-27）

- 增加共享的有界 OOXML parser：Word 结构与引用故事、Excel 实际单元格字符串/数值/缓存公式、PowerPoint 显示顺序和备注；沿用同一已校验 FD、持久队列及真实 embedding。摘要 Office 路径复用，移除正则去 XML 标签/吞读取错误的重复代码。详细支持范围与资源限额见 AI-OFFICE-EXTRACTION。
- 标准生成器文件使用 python-docx 1.2.0、openpyxl 3.1.5、python-pptx 1.0.2。固定 ZIP/core 时间后两次生成字节一致，最终 DOCX 830849 B、XLSX 5092 B、PPTX 34039 B；SHA 见 `/tmp/cloudnest-office-fixture-hashes.json`，生成器与文件一同入库。没有模型输出 fixture。
- 单元验证包括三种生成器文件、XML实体/跨run/共享字符串/工作表及slide顺序/注释、Strict命名空间，以及坏包/CRC/DTD/深度/展开/输出/中央目录/并发/取消；最终追加 Word 孤立页眉排除、PPT 自动页码不能假装正文和 snippet_offset_basis 断言。`make -C cloudnest_go check test` 最终构建/vet/全部 race 单元通过，日志 `/tmp/cloudnest-office-verified.log`；组合标签编译、仓库/diff 检查通过。
- `scripts/test-ai-search.sh` 第一轮 16 项顶层测试通过（22.360s）；加入摘要接口复用后 **17 项通过（24.839s）**，日志 `/tmp/cloudnest-office-integration-final.log`。其中五个 Office 子用例分别验证三个有效文件在模型断开后 retry/model_unavailable，以及坏包 extraction_failed、旧 .doc unsupported_type，均无部分结果；摘要测试证明实际提取文本被发送给生成端点，跨用户 403、生成端点注入 503 后接口 502、坏包 422 且不送模型/不记成功。注入端点只用于错误/请求协议验证，不冒充真实摘要。
- 随后 Word 引用筛选及提取偏移标记的最终相关单元通过（aiindex 2.672s/service 2.311s）；Office 两项专门回归再次通过（10.084s，`/tmp/cloudnest-office-target-final.log`）。最后 PPT 自动页码排除另由最终全部单元覆盖。
- 普通完整 **250 项顶层 race PASS（360.572s）**，exit 0，无 FAIL/DATA RACE，原 `-timeout=6m` 未调整；日志 `/tmp/cloudnest-office-full.log`。这轮在最后的 Word 引用筛选、PPT 自动页码排除及新增偏移字段之前启动，最终这些变更由对应单元/Office 专项/真实模型验证；不声称重新执行了另一轮全部传输测试。
- 首次真实 Office 测试因错误调用不存在的 app.NewRouter **编译失败**（`/tmp/cloudnest-office-live.log`）；修复为既有容器路由构造后实际模型链路通过（6.580s）。固定 fixture core 元数据后再次通过（6.523s）；Word 引用筛选后的三格式实际链路通过（函数 5.19s / 包 7.823s，`/tmp/cloudnest-office-live-reference-final.log`）。真实模型使用 1024 维 Ollama embedding，实际上传/切块/向量入库/公开混合查询，每种目标文件第一且含 semantic 来源和片段；这不是完整质量评估。
- 前提交 0fc5e77 的 PR/push CI 已精确核对全部成功（40390249796、40390240294）。当前 Office 提交须另查精确 SHA；没有合并、部署或修改生产库。

- 最后对最终生产源码运行完整 `scripts/test-ai-index-model.sh`，**五项真实模型测试全部 PASS（26.010s）**，exit 0：10k 精确扫描 7.50s、实际生产服务/公开重建 9.20s、实际混合查询 2.07s、增量更新 2.42s、三种 Office 检索 2.87s。日志 `/tmp/cloudnest-office-model-suite.log`；本轮 10k 单次查询 1.494429875s，仍是两个真实向量的逻辑副本实验，不是独立语料/生产并发质量。它覆盖最终 Word 引用与 PPT 自动字段过滤、固定 fixture 和偏移标记。

### G04 PDF 与扫描页 OCR（2026-10-27）

- 增加 `internal/pdfextract`：真实 Poppler 子进程、同 FD 输入、分页文本、无文字页 PNG 渲染、大小/页数/并发/CPU/时间/输出限额；Linux 内核 AS 限额与 macOS RSS 监测采用不同实现，未把采样阈值冒充硬 RSS 保证。配置和限制见 AI-PDF-EXTRACTION。
- 四个 reportlab/Pillow/pypdf 合成 PDF 已入库，生成两次 SHA-256 一致。双页文字和扫描票据渲染检查通过；票据无文字层，由真实视觉模型读取商品/金额/IP，不使用预制转录。
- 首次子进程输出限额测试失败（20.690s）：嵌入 `bytes.Buffer` 暴露 `ReadFrom`，`io.Copy` 绕过自定义 Write。已改私有 buffer，输出超限立即取消；后续真实 parser/race 测试通过（2.766s），扩展限额/环境/源大小和替换路径仍读原 FD 的最终专项通过（pdfextract 3.291s / service 1.682s）。首次失败未计为通过。
- 独立一次性 Alpine 3.22 容器安装真实 Poppler 后，Linux arm64 编译的 8 项 parser 测试全部通过，包括真实文字/扫描渲染、加密与页数拒绝、取消/输出限额，以及原生 exec 后 CPU=15s、FD=64、文件增长=0、AS=786432 KiB、无父进程测试秘密环境。容器已自动删除；Linux 运行早于新增的替换路径断言，该断言最终已在 macOS 通过。此测试未测恶意解析样本的峰值内存。
- `make check test` 构建/vet/全部 race 单元通过，组合 `integration,aisearch,aimodel,performance,network` 编译通过（0.740s），最终 vet/仓库/diff 检查通过。单元新增视觉协议拒绝：错模型/未完成/长度截断/空输出/无效 JSON/前后 digest 改变；合成 HTTP 响应不当作 OCR 能力证据。
- 检索/控制/增量/Office/PDF 共 18 项 race 专项通过（28.138s）。其后新增 PDF 手动摘要权限测试，PDF 两项专项通过（10.464s）：工具缺失和模型故障 retry、加密与页数限制 failed、无部分 document/chunk、读取租约释放；摘要先拒绝跨用户 403、坏 PDF 422 不触达模型、真实提取文本进入生成请求且注入 503 后返回 502/不写成功。CI 已显式安装 Poppler 并运行 PDF 专项。
- Ollama 端点连接拒绝且进程/端口均不存在后，恢复本任务 loopback 服务；未仅凭观察超时重启。首次 PDF 上传→实际提取/OCR→真实向量→公开语义检索通过（64.746s）。最终完整 **六项真实模型测试通过（77.525s）**：10k 扫描 8.02s、实际生产服务/重建 9.42s、混合检索 2.18s、增量 2.43s、Office 2.85s、PDF 50.70s。新增 PDF 文字文档由独立生产 server 自动消费并 SIGTERM 退出，扫描票据经真实 qwen3-vl 转录后落库，断言 Laptop、5999.00、192.0.2.42 和 OCR 页标记，目标检索第一且含 semantic 来源。日志 `/tmp/cloudnest-pdf-all-model.log`。
- 本轮 10k 单次查询 1.495824291s，40,960,000 向量字节，第一 cosine=0.818942；仍为两个真实向量的逻辑副本，不是 10k 独立语料、并发或 Recall/MRR 评价。
- 首次完整普通 race 回归在 239 项已通过后触发原六分钟总期限（363.927s 包退出），当时运行 TCP 上传暂停 remote 子项 15 秒，此前无断言失败；同机有真实模型与其他一次性数据库套件并行。保留 `/tmp/cloudnest-pdf-full.log`，不计通过，其他工作已退出后按原六分钟期限单独重跑：**最终普通 250 项 race 全部通过（359.521s）**，exit 0、无 FAIL/DATA RACE，日志 `/tmp/cloudnest-pdf-full-isolated.log`。G04 尚未完成：独立图片/视觉/EXIF、旧二进制 Office、复杂 PDF/OCR 准确率与六类查询完整评估仍待做，生产数据库未操作。前 Office 提交 a6f039d 的 PR/push CI 均已完成且成功（40433982449 / 40433980215）。


## 2026-10-28 图片视觉与 EXIF 日历检查点

- `make -C cloudnest_go check test`：build/vet/全部 race 单元通过。新增图像/EXIF/结构化响应测试；缩略图预算测试移入共享 imageprep 包，原断言保留。
- `CLOUDNEST_TEST_POPPLER_BIN=<实际 Poppler bin> ./scripts/test-ai-search.sh`：21 项顶层测试 PASS，49.355s，包含新增拍摄年份半开边界/未知日期/授权撤销和坏图片/模型不可用不发布；随后新增 Schema 专项单独 PASS（3.988s），证明只读检查不修表、显式迁移保留旧正文且不伪造拍摄/OCR 来源。CI 将运行全部 22 项。
- 单独实际图片模型测试最终 PASS（函数 127.72s / 包 129.651s）。实际上传无语义文件名的合成海边图和票据，调用 qwen3-vl:4b 与 qwen3-embedding:0.6b；分别持久化无文字/有文字标记、真实描述/标签/digest/1024 维向量，票据断言 Laptop、5999、192.0.2.42。海边图的合成 EXIF 保持本地日历，票据无拍摄时间；真实查询目标首位且含 semantic，跨用户/回收查询为空。
- 图片协议首次真实调用失败：Ollama 0.31.1 原生 grammar 拒绝 JSON Schema 的 `maxLength: 8192`，返回 400，任务保持 retry 而无部分发布。去掉模型端字符串长度约束，保留生成 token/HTTP 体积与本地严格校验后成功。第二次运行海边通过，随后日志时间从 21:41 跳到 22:14，读租约取消并失去任务租约，整组判失败；恢复后重新运行通过，没有将失败计作成功。
- 初次恢复测试还因 Docker daemon 未运行而未进入套件；通过本机 Docker 应用恢复后继续，只使用脚本创建的新 MySQL/Redis 容器。全部组合标签编译通过（0.722s），仓库卫生检查通过。

这些图片仅是功能冒烟夹具，生成方式、原始提示和合成日期见 integration/testdata/images/README.md；未获得真实语料 Recall/MRR 或峰值 RSS 结论。旧手动 OCR、GPS/相机信息解析和其余格式继续列为未完成。

最终全部真实模型七项 PASS（172.409s）：10k 精确扫描 6.56s、生产服务/重建 10.26s、混合检索 2.12s、增量 2.67s、Office 2.78s、PDF 47.07s、图片 98.96s。全部使用本机真实 Ollama 与一次性数据库；图片两项实际查询首位含 semantic，旧普通回归独立于模型套件执行。

最终复查发现 encoding/json 会替换非法 UTF-8，因此模型 HTTP 层新增原始字节校验；故障响应实际包含 0xff，确认整项拒绝且不返回部分描述/digest。最终 aiindex race 单元通过（2.618s）。该拒绝路径修正在上述完整模型/普通回归启动后加入，不将此前运行声称为已覆盖这条新错误路径。

普通完整 250 项 race 集成最终全部 PASS（342.872s，exit 0），无 FAIL/DATA RACE，保持原六分钟期限；日志 `/tmp/cloudnest-image-full.log`。本机模型套件全部结束后单独启动普通回归。最终提交的 Linux CI 另按精确 SHA 核验，不以旧提交通过状态代替。


## 2026-10-28 手动 OCR、GPS 与当前源发布

上一图片提交 dd6baff6859786f474a06f78b069360a1cec3a24 的 PR CI 40591164475 与 push CI 40591156645 均全部 SUCCESS（build-test/vulnerabilities）；这些结果不冒充下述未提交改动的 CI。

- 新 GPS/相机 parser、共享视觉准入及取消单元通过；完整 build/vet/race 单元通过，go mod verify 与仓库检查通过。去除 goexif 直接依赖，没有新增解析库。
- 全部检索/控制/增量/格式/手动 OCR 专项 **27 项 PASS（44.787s）**，包括 read grant 撤销、实际版本替换、回收发生于模型处理中、审计失败回滚、只读 source_hash Schema 检查/显式迁移、旧来源数据保留但不冒充当前内容、并发 upsert 与空 OCR 清空。
- 首次手动协议/真实模型测试失败：测试 fixture 直接构造 Config，未配置 AIOCRModel，服务在模型初始化阶段返回 502。生产 Config 有默认值。仅给新测试明确配置 qwen3-vl:4b 后，原断言通过；未将 502 改成允许值。
- 真实手动 API 两张图片单独通过（函数 129.04s / 包 130.957s）：票据实际识别 Laptop/5999/192.0.2.42，返回合成相机/GPS/负海拔；无文字海边图返回空 OCR/空文档摘要，保留合成拍摄时间/偏移。该首次成功发生在随后补 source_hash 之前，最终完整模型回归另记录。
- 视觉准入测试初版的 HTTP 假服务未读请求体便等待连接取消，导致 httptest.Close 挂起。确认具体测试 PID 后发 SIGQUIT 保留堆栈（52.883s，判 FAIL）；栈位于测试 handler 等待处。修改夹具先读完请求体，保留“两种入口占满两个名额、第三次拒绝、取消释放”原断言，最终 race 单元通过（aiindex 3.240s / imageprep 2.575s）。没有修改产品取消行为来迁就夹具。

HTTP 协议夹具只用于错误/并发边界测试，不替代模型识别验收。手动结果新增源摘要需显式迁移；历史 metadata/任务保留，旧来源未知行不自动补摘要。仍未覆盖其余图片格式、完整语料效果或生产集群压力。

最终全部真实模型 **8 项 PASS（289.963s）**：10k 扫描 7.76s、生产服务/公开重建 7.80s、混合 2.06s、增量 2.26s、Office 2.75s、PDF 50.35s、图片 120.09s、手动 OCR 92.68s。该组已包含 source_hash 发布/筛选代码。随后补充非法 tags 响应的 502 映射、有限失败码和将标签校验提前，最终五项手动专项全部 PASS（12.395s）；service/handler race 单元通过（1.920s/2.680s）。全部组合标签编译通过（0.817s）。普通回归单独运行，记录另附。

最后将手动服务的三分钟上下文提前到授权/Pin 之前，并保留源验证被取消时的原始上下文错误；service race 单元通过（1.752s），handler 使用已通过缓存。这项期限覆盖修正晚于完整模型/普通回归编译，前述运行不声称覆盖新增期限位置。

本批普通完整 **250 项 race 集成 PASS（347.529s，exit 0）**，无 FAIL/DATA RACE，原六分钟期限不变；真实模型套件结束后独立执行。日志 `/tmp/cloudnest-manual-full.log`。最终提交的 Linux CI 状态另按 SHA 核验。

## 2026-10-28：六类真实检索评估

`make ai-eval` / `scripts/test-ai-retrieval-eval.sh` 与原 `make ai-model` 分开。前者要求绝对新报告路径 CLOUDNEST_AI_EVAL_REPORT 和原生 Poppler 目录 CLOUDNEST_TEST_POPPLER_BIN，使用 `integration,aimodel,aieval`、race、15 分钟总限额、全新 MySQL/Redis；未改变普通六分钟期限或生产请求预算。CI 编译完整标签并执行无需模型/数据库的分页响应契约测试，不执行真实质量评估。

- 指标/清单 race 单元通过（1.732s）；首次标签编译通过（0.719s）。
- 首次实际执行 30 文件索引成功，但评估器误读 total，第一查询断言失败，包 259.916s。日志 `/tmp/cloudnest-eval-baseline.log`，报告 AI-RETRIEVAL-BASELINE-20261028.json（completed=false）。改为 pagination.total；一次字段替换不完整导致编译失败，修复后契约测试通过（0.912s/0.720s）。
- 第二次实际执行包 219.828s，24 查询全部执行，质量失败。完整原始报告 AI-RETRIEVAL-BASELINE-V2-20261028.json；日志 `/tmp/cloudnest-eval-baseline-v2.log`。不将非零退出隐藏为成功，也未修改标签或质量门槛。
- 初始评估器 `make check`、完整 race 单元通过（`/tmp/cloudnest-eval-check.log`、`/tmp/cloudnest-eval-unit.log`）。候选门槛/配置类型修改后 config/service race 单元通过（1.640s/1.806s）；最终 `make check test` 通过（`/tmp/cloudnest-eval-final-unit.log`）。
- 上一手动 OCR 提交 210e0a29dda66af957c83182c92a874ccdf3093b 的 PR 40650376141 / push 40650369377 两次 Backend verification 均 SUCCESS。它们不验证本轮新代码，后续 CI 按精确 SHA 核验。

后续真实运行和回归证据如下；G04 和总体目标保持进行中。

- 候选阈值校准 `0a55bdc` 的全量评估 **FAIL（262.479s）**：dev 通过、heldout 因海岸图片漏召回和发票排序失败，完整报告 AI-RETRIEVAL-CALIBRATED-20261028.json，日志 `/tmp/cloudnest-eval-calibrated.log`。没有据 dev 通过提前认定质量完成。
- 查询指令/日历分离后 aiindex/service race 单元通过（2.793s/2.406s），组合标签/分页契约通过（0.933s），`make check test` 通过（`/tmp/cloudnest-eval-query-check.log`）。
- 同一清单先执行 dev-only 实际评估 **PASS（263.238s）**，再执行 all **PASS（252.296s）**。报告 AI-RETRIEVAL-QUERY-DEV-20261028.json、AI-RETRIEVAL-QUERY-ALL-20261028.json，日志 `/tmp/cloudnest-eval-query-dev.log`、`/tmp/cloudnest-eval-query-all.log`。全量两组 R@5=0.958333、MRR=1/0.916667，负例6/6空结果、六项边界通过；发票族 R@5=0.75 及误匹配仍未解决。已暴露保留集不等于盲测。未再次重复上一检查点的八项模型冒烟作为本轮证据。
- 最终本地 `scripts/test-ai-search.sh` **27 项 PASS（45.716s）**，无 FAIL/DATA RACE，日志 `/tmp/cloudnest-eval-protocol.log`，没有降低三分钟专项期限。
- `e72e7898c632abf28f334630559719c15eabac53` 的 PR CI **40698520271** / push CI **40698511791** 均 SUCCESS。已核对 steps：依赖校验、构建/vet/race 单元、普通隔离集成、真实网络套件、AI 专项、performance/aimodel/aieval 编译/分页契约、漏洞扫描均通过。普通完整集成本轮以该 Linux CI 为证据，不冒称又执行了一遍本地 250 项。
- 一次 push 返回本地代理 1082 连接失败和非零退出；直接 `ls-remote` 核实远端已是 e72e789，随后 CI 也确认同 SHA。没有据错误文本重建分支或改系统代理。此前 afebb0674503a657d91fc0257be61d0513f2152f 的 PR/push CI 40695344082 / 40695333973 也均通过。

后续只补报告/说明的提交以新 SHA 单独核验 CI；上面的全量评估证明的是 e72e789 代码，标签/门槛保持固定。HEIC/HEIF/WebP、旧二进制 Office、复杂语义/rerank、独立语料与资源压力仍未完成。

## 2026-10-29 重排协议与 SQL 竞态

- `508a54e`：新增真实 Ollama 二元 token 评分、六秒整批预算和共享 OCR 名额；可选排序前 20 条、保留尾部、失败全量回退、模型后再次 SQL 验证。`make -C cloudnest_go check test` PASS（日志 `/tmp/cloudnest-rerank-check.log`）；服务/provider/config 专项 race PASS（`/tmp/cloudnest-rerank-service-unit.log`）。
- `scripts/test-ai-search.sh` PASS，包 **51.615s**，日志 `/tmp/cloudnest-rerank-protocol.log`。日志实际有 **27 个顶层测试**；新增一个重排测试包含撤权、撤权后模型失败、重命名、源替换、代次更新五个子用例。模型返回是协议夹具，SQL 与公开 API 为真实执行。此前口头计数“28 项”有误，以此日志计数为准。
- `integration,aisearch,aimodel,aieval` 组合标签及分页契约 PASS（0.726s），日志 `/tmp/cloudnest-rerank-eval-compile.log`。
- `14fb1a6`：复核发现 JSON 缺失 logprob 会落成 float64 零值，改为必须存在的指针字段，拒绝缺失/null，不推测概率；aiindex/service race PASS（2.655s/2.297s），日志 `/tmp/cloudnest-rerank-presence-unit.log`。
- 两轮实际 18 对开发文本预检与来源/提示/模型哈希详见 AI-RERANK；不能代替全 API 评估。首轮预检脚本随后修改，第二轮记录最终源哈希；一轮启动前 503 没有进入评分，已如实记录。
- 完整真实 API 重排评估以独立 JSON 记录执行状态；只有 completed/pass 及逐条实际 applied 状态才能证明相应范围。当前未把重排或 G04 标记完成。

复现完整实际重排：在六类评估命令设置 `CLOUDNEST_AI_EVAL_RERANK_MODEL=qwen3-vl:4b`（或另一个已安装并验证的兼容模型）；仅改变本轮测试容器的应用配置，不修改用户 .env。仍使用原标签/门槛，报告增加模型 digest 与每条重排状态/分数。配置模型却发生回退时评估失败，即使基础检索指标通过也不冒充重排成功。

- 完整实际重排已执行 **PASS 296.575s**，函数 294.58s。代码 `508a54e`，日志 `/tmp/cloudnest-eval-rerank.log`、报告 AI-RETRIEVAL-RERANK-20261029.json。30 文件/24 查询，15 applied / 9 单候选或空结果 skipped / 0 fallback，dev/已暴露 heldout R@5=1、MRR=1，6/6 负例为空，六项边界通过；发票族 R@5 从 0.75 改善到 1。配置查询及结果尾部仍有误匹配，见 AI-RERANK，未声称全结果精确。
- `508a54e` 的 PR/push CI 40821274600/40821269034 被后续提交按并发工作流取消，**不是通过**；`14fb1a6` 的 PR/push CI 40821445728/40821438853 已启动，待按精确 SHA 核对结果。不要把上一个 26894d2 的绿色状态冒充本次检查。

后续核验：`14fb1a6` 的上述两个流水线均因后续提交取消，不记通过。报告提交 `2a4cd353fe3836d8f768f7358079006d82a92348` 的 PR **40822104735** / push **40822099118** 均 SUCCESS；完成构建/vet/race、普通隔离集成、网络、AI 专项、组合标签/分页契约及漏洞检查。

## 2026-10-29 扩展压力集失败基线

- 先提交 `3609763` 冻结 stress-v2：48 文件、24 新查询，清单 SHA `a60973d6b4b4d6ee7cab5fa1df732526e53af61f8a6669c18f4c9a70e2da9776`。原 v1 源和门槛不变，新增近似技术、物品、签约/付款状态干扰及私有样本。指标/清单 race PASS（1.722s），评估标签/分页契约 PASS（0.786s）。
- 全量实际运行 **FAIL 340.159s**，日志 `/tmp/cloudnest-eval-stress-v2.log`、报告 AI-RETRIEVAL-STRESS-V2-20261029.json。48/48 文件、24/24 查询、六项权限等边界完成。正例两组 R@5/MRR=1，负例空结果 dev=0/3、heldout=1/3；另一次重排超时，19 applied / 1 fallback / 4 skipped。没有隐藏非零退出或放宽六秒请求预算。
- v1 通过不代表扩展问题已经解决。保留失败报告和标签；仅检视开发集逐条分数进行下一步诊断，所有 split 仍对实现者可见，不称盲测。专用模型下载与推理验证尚未完成。


## 2026-10-30 约束模型实验归档

专用 0.6B Torch 预检 v1/stress-v2 均完成但仍有高分误报；18 对提示比较与 312 对紧凑结构化判定也未达到过滤要求。数据、可复现脚本与局限见 AI-RERANK，未把进程退出 0 等同于产品质量通过。

`909432c8d6fffa43def1454d0db32049e083ba3f` 的 PR **40896369338** / push **40896358173** 均已核实 completed/success；这是该提交的 CI，不覆盖随后 WebP 源码。

## 2026-10-30 静态 WebP

新增有损/无损/透明静态图片解码、RIFF/EXIF 资源和结构边界，复用现有缩略图/AI 源与共享预算。完整 `make check test` 通过；实际隔离模型/缩略图三项集成 **PASS 89.260s**，其中真实模型索引和语义搜索 **79.96s**；漏洞扫描未发现可调用漏洞（3 个未调用模块公告）。日志与范围见 AI-WEBP。没有重新执行完整 v1/stress-v2 质量评估，也没有因格式测试通过更改质量状态。

本轮 AI 搜索专项 **28 个顶层测试中 27 项通过、1 项跳过（49.003s）**，含新增有效 WebP 遇模型故障时 retry、损坏 WebP 失败时无部分结果两个子用例；日志 `/tmp/cloudnest-webp-ai-search.log`。

以本轮日志 `=== RUN` 且不含子路径逐项计数为 28；此前本轮口头沿用 27 不准确，现已纠正。组合 integration/aisearch/aimodel/aieval 标签及实际分页契约测试通过（0.507s）；首次使用错误 test pattern 只完成编译，随后以精确 TestAIEvaluationResponsePagination 重跑，不把空匹配当作执行。

## 2026-10-30 HEIC 原生解码

完整 make check test 通过；原生 C 编译与最终 imageprep/handler/config race 通过，实际单图/EXIF/大图缩放已执行。首轮 API 集成 FAIL 70.273s，暴露测试 OCR 模型配置和缩略图扩展名遗漏；修复后隔离真实模型/依赖故障/损坏输入三项 **PASS 122.227s**，实际模型索引/搜索/手动 OCR/缩略图子项 **113.62s**。AI 专项 **29 项中 28 项通过、1 项跳过（53.477s）**，完整标签与实际分页契约 PASS 0.895s。脚本 scripts/test-heif-model.sh 独立使用六分钟限额，不增加原 make ai-model 的运行集合。完整日志、助手后续严格化及平台局限见 AI-HEIF。

已确认 c5fe0d1 的 PR/push CI 40981958021/40981953591 均成功；后续 HEIF 提交以自身 CI 为准。GitHub 直连两次 EOF 后使用用户既定 127.0.0.1:1082 代理成功查询，未改系统代理。

2026-11-01 在 Alpine Linux arm64 容器内实际构建并执行 HEIF 助手，三个原生样本通过（`TestHEIFNativeOptIn` 0.10s）。入口、归档摘要校验、首次工具参数失败与修复见 [HEIF 记录](AI-HEIF.md)。Linux API/Ollama 全链路另行验收。

2026-11-02，配置正文 IP 条件新增真实 SQL/公开 API 回归，验证精确地址、域名和地址前缀干扰、未发布索引、跨用户和撤权，专项包 4.107s。AI 专项首次运行 30 个顶层测试，29 项通过、1 项跳过（51.530s）。构建、vet 与 race 单元通过。固定 48 文件/24 查询的全链路压力评估 **FAIL 358.482s**，六个负例有两个为空，配置族结果改善，见 [评估记录](AI-RETRIEVAL-EVALUATION.md)。报告保留原始排序与失败状态。

2026-11-02 复核本地日志时发现，上述三次统计将启动数当作通过数。缺少 CLOUDNEST_TEST_POPPLER_BIN 时，一个 PDF 顶层测试和另一个测试中的四个 PDF 子用例会跳过。已显式配置 Poppler 并重新执行当前 AI 专项，30 个顶层测试全部通过，无跳过，包耗时 60.391s（`/tmp/cloudnest-ip-poppler-aisearch.log`）。提交 4328e8e 的 PR 41368659078 和 push 41368654870 两次 CI 均通过。

G04 显式技术名条件回归通过。真实 API 与隔离 MySQL/Redis 验证完整名称、近似名称拒绝、文件名不作正文证据，以及与已有配置 IP 条件共存。使用原生 Poppler 的 AI 专项共 31 项顶层通过（69.491s，`/tmp/cloudnest-g04-named-subject-search.log`），service/aiindex race 通过。冻结 stress-v2 的真实模型评估已启动于分块边界加严之前，质量结果另记。

2026-11-13，冻结 stress-v2 的早期显式技术名实现完成实际评估，整组 **FAIL 391.358s**，负例空结果 4/6，五条查询重排超时。报告的代码来源、指标变化和剩余失败见 [评估记录](AI-RETRIEVAL-EVALUATION.md)。

G04 CI 在 Go 1.26.10 上报告可达的标准库公告 GO-2026-6859。Go 1.26.11 下本地 `make check test` 通过，`make vuln` 未发现可达漏洞，仍有 3 个不可达模块公告。未修改扫描规则。工作树内已有的 blob 测试文件移动未纳入提交，完整检出以当前提交 CI 为准。

2026-11-13，明确文档主题条件的 `make check test` 通过。使用原生 Poppler、隔离 MySQL/Redis 的检索专项 45 个顶层测试通过、零跳过（104.305s）。冻结 stress-v2 实际模型评估 **PASS 323.957s**，48 文件、24 查询、6/6 负例为空，11 条实际重排且零回退。指标及局限见 [评估记录](AI-RETRIEVAL-EVALUATION.md)。

## 2026-11-14 G04 BMP 与原版评估复跑

- BMP/WebP 缩略图集成 **通过（包 11.200s）**：验证实际图片、跨用户拒绝；BMP 另验证超出尺寸的头部在解码像素前返回 413。日志 `/tmp/cloudnest-g04-bmp-thumbnail-20261114.log`。
- 两种格式均通过真实 Ollama 模型的可见文字识别、1024 维向量、语义命中、跨用户不可见及源租约释放验证：BMP 61.80s、WebP 73.33s，包 139.709s。日志 `/tmp/cloudnest-g04-bmp-real-20261114.log`。
- 原版 v1 固定集未完成。11 月 13 日的尝试停在第 16 个文档，未评估查询；11 月 14 日 09:08 重跑在第 3 个文档 `photo-unknown` 返回 `extraction_limit`，共 2 个文档已索引、0 个查询，未生成本轮相关性指标。保留 `/tmp/cloudnest-g04-evidence-v1-20261113.json` 和 `/tmp/cloudnest-g04-evidence-v1-retry-20261114.json`。本记录不改变已完成的 `stress-v2` 结果。
- 同时执行 v1 时，首次 `make check test` 的 PDF 子进程溢出测试正确拒绝输出，但 5.70s 超过测试的 5s 断言。错峰重跑 `make -C cloudnest_go check test` 全部通过（PDF 包 6.094s）；保留两次日志 `/tmp/cloudnest-g04-bmp-check-20261114.log`、`/tmp/cloudnest-g04-bmp-check-serial-20261114.log`。
- 独立复跑原版 v1 **通过（测试 280.90s，包 282.878s）**。相同夹具与门槛，30 份文档、24 条查询，开发集和保留集 Recall@5/MRR@10 均为 1，6/6 无答案查询为空；6 项权限、日期、回收站和模型降级边界全部通过。批量重排应用 15 条、跳过 9 条、无回退，最慢请求 2.715s。[完整报告](AI-RETRIEVAL-DOCUMENT-EVIDENCE-V1-20261114.json) 记录 `9edbed1` 的代码、模型摘要与工作区差异摘要（差异是原有的 `internal/blob/integrity_reader_test.go` 本地删除，未纳入提交）。旧失败记录仍保留。单次成功不能解释第一次超限的确切原因，也不能代表独立语料或峰值资源表现。

## 2026-11-02 G05 独立身份

`scripts/test-integration.sh -run '^TestAgent'` 通过五项 race 集成，包耗时 9.574s。实际编译的服务完成 TLS 请求、注册码兑换、心跳及撤销。低权限账号缺少 TRIGGER 时，普通 definer 视图初版无法验证定义，已改为只读 definer 例程。首次例程测试因测试用户缺少授予权限失败，调整一次性数据库的授权后验证了触发器缺失、同名定义漂移和显式迁移拒绝覆盖。脚本只对新测试数据库授权。构建、vet 与全量 race 单元通过。详见 [G05 记录](G05-DEVICE-IDENTITY.md)。

第一次普通全套运行发现归档回收和上传清理拒绝了四个新触发器。原传输清理契约拒绝库内的任何触发器。现先验证维护连接的元数据可见性，再读取完整触发器清单，核对名称、目标表、事件、时机和实际动作。未知触发器、缺失触发器、同名改写及权限不足均拒绝清理。针对触发器漂移、隐藏触发器和受影响的归档/上传路径重跑通过，包耗时 14.586s，见 `/tmp/cloudnest-g05-agent-transfer-guard.log`。

官方 FRP 0.71.1 已用于实际 TCP/HTTP/HTTPS 回环转发测试，三个请求均到达上游，race 包通过（1.909s）。本次启动者是测试程序。Agent 派发、进程控制及重连仍待验收。

## 2026-11-03 G05 配置边界及回归诊断

G00/G01 状态再次核对。PR #1 仍开放，原始漏洞基线检查失败。PR #2 仍开放并基于 G00 分支，`588a187` 的构建/测试及漏洞检查全部通过。当前 G05 分支包含该提交，自定义权限下的 me/logout、固定时刻随机 JTI、独立登录会话及客户端契约回归保留。

触发器修复 `f631cc9` 的两次远端 CI 已通过，运行 ID 为 `41396504541`、`41396499491`。本机修复后的完整集成仍以失败记录，包耗时 360.712s，触发六分钟总时限。此前 231 个顶层用例通过、无顶层失败，超时时跨实例暂停用例仅运行了 4 秒。该用例需要等待真实 20 秒心跳检查。独立重跑该用例通过，用例 22.10s、包 25.577s。保留 `/tmp/cloudnest-g05-full-fixed.log` 和 `/tmp/cloudnest-g05-config-api.log`，不将局部通过写成完整套件通过。

新增配置回归覆盖 YAML 标量原值保留、注入/模板/边界拒绝，以及实际编译 TLS 服务的预览、保存、历史和回滚响应脱敏。官方 FRP 0.71.1 用含空格、冒号和井号的凭据验证三条实际隧道仍通过，race 包 1.891s，日志 `/tmp/cloudnest-g05-frp-native-quoted.log`。构建、vet、全量 race 单元、模块校验及仓库检查通过。

最终按测试清单将普通套件分为 `^Test[A-M]` 与 `^Test[N-Z]` 两批串行运行，各自使用新建 MySQL/Redis，并保留 race 和每批六分钟期限。两批分别 **92 项通过（140.961s）**、**151 项通过（263.567s）**，合计 **243 项**，无失败、跳过或数据竞争。通过用例集合与 `go test -tags=integration -list '^Test' ./integration` 清单逐项相等，无遗漏或重叠。命令为 `scripts/test-integration.sh -run '^Test[A-M]'` 和 `scripts/test-integration.sh -run '^Test[N-Z]'`，日志为 `/tmp/cloudnest-g05-config-batch-am.log`、`/tmp/cloudnest-g05-config-batch-nz.log`。这是分批完整覆盖的结果，单次默认六分钟命令在本机超时的记录保留；脚本默认超时和 CI 完整套件入口未改动。新增 TLS 配置用例自身耗时 3.89s。

## 2026-11-03 G05 加密配置

新增 AES-256-GCM 配置写入、绑定设备/版本的认证数据、私有密钥环加载、事务审计和显式审计/迁移 CLI。单元测试覆盖随机 nonce、逐字节篡改、跨设备/版本搬用、错误密钥、未知版本、明文拒绝、密钥文件权限/链接/体积及格式错误。实际编译的 TLS 服务验证新配置数据库中不再含凭据明文，回滚内容相同但密文和版本身份不同，管理响应仍脱敏，保存/回滚审计保留来源 IP。

首次专项集成失败源于测试共用一次性数据库，先前配置记录仍被全库迁移扫描到。已仅回收各测试自己创建的配置并将业务计数限定到本设备，没有更改迁移的全库范围。原失败日志保留在 `/tmp/cloudnest-g05-encryption-api.log`。修正后的三项 FRP 专项通过，包耗时 10.339s，日志 `/tmp/cloudnest-g05-encryption-api-v2.log`。实际 CLI 覆盖只读审计、明文迁移、重复执行不改写、缺旧密钥失败、旧密钥重加密及退役后读取；仓储测试覆盖越权、密文搬用、审计失败回滚、损坏行停止及重新执行恢复。

前一配置边界提交 `d6d4d46` 的 PR CI `41580652999` 和 push CI `41580647351` 均已通过，当前加密提交的 CI 单独核验。部署和剩余风险见 [配置加密](FRP-CONFIG-ENCRYPTION.md)，未操作生产配置或真实凭据。

加密版本最终按完整清单分批通过 **94 + 151 = 245 项普通 race 集成**，两批包耗时分别 186.731s、250.538s，无遗漏、重叠、失败、跳过或数据竞争。仍使用原隔离脚本、每批六分钟期限，日志 `/tmp/cloudnest-g05-encryption-batch-am.log`、`/tmp/cloudnest-g05-encryption-batch-nz.log`；实际通过集合与当前 `go test -tags=integration -list '^Test'` 清单相等。构建、vet、全量 race 单元、darwin/linux × amd64/arm64 四目标构建及仓库检查通过。新增系统调用只用于读取私有密钥文件，未修改宿主密钥、生产数据或历史备份。

## 2026-11-04 G05 持久命令

前一配置加密提交 `6779778` 的 PR `41582159454` 与 push `41582152998` CI 均通过。当前命令批次新增 agent_command 表、显式迁移/启动索引检查、管理端幂等入队、设备租约领取/续租、限定配置读取及幂等终态回执。

首轮并发测试失败，日志 `/tmp/cloudnest-g05-command-api.log`。默认 REPEATABLE READ 的管理事务先读取所有权提示再等待设备行锁，后续普通查询仍使用旧快照，导致并发相同请求 ID 触发唯一约束错误。事务改为 READ COMMITTED 后，原测试通过；追加不同请求并发争用最后两个队列名额，验证最多 32 条活动命令。保留唯一索引和原断言，没有将重复键异常静默视为成功。

四项专项在 `/tmp/cloudnest-g05-command-api-v3.log` 通过（9.341s），覆盖实际编译 TLS 服务、用户 JWT 拒绝、跨设备拒绝、配置内容变更检测、回执重试、领取/完成审计故障回滚、租约到期重领及旧回执拒绝、凭据代次隔离、命令期限和重试上限，以及索引丢失后启动失败。进一步将命令时间以数据库 UTC 微秒值和独立 DATETIME 编解码保存，避免 DSN loc=Local 影响租约；第五项用 UTC 与 Asia/Shanghai 两个实际连接双向入队、领取、续租和完成，最终五项专项通过（12.238s），日志 `/tmp/cloudnest-g05-command-api-v4.log`。

服务管理器重建使用相同数据库记录恢复状态。上述结果不替代 Agent 本地执行记录、实际进程崩溃对账和断线重连验收，见 [命令协议](FRP-DURABLE-COMMANDS.md)。

最终普通 race 集成按清单分批通过 **99 + 151 = 250 项**，包耗时 154.721s、244.380s，无遗漏、重叠、失败、跳过或数据竞争。每批保留原六分钟期限，日志 `/tmp/cloudnest-g05-command-batch-am.log`、`/tmp/cloudnest-g05-command-batch-nz.log`。构建、vet、全量 race 单元、darwin/linux × amd64/arm64 四目标构建与仓库检查通过。测试使用新建隔离 MySQL/Redis，本批未操作生产数据库。

完整回归后进一步要求所有失败的配置响应也不包含测试凭据，针对性重跑实际 TLS 配置/回执用例通过，包耗时 6.393s，日志 `/tmp/cloudnest-g05-command-disclosure.log`。生产实现未因此更改。

## 2026-11-04 G05 前台 Go Agent

前一持久命令提交 `dba212c` 的 PR CI `41749572937`、push CI `41749567346` 均完成并通过。本批新增前台 Agent CLI、HTTPS 客户端、私有状态与继承锁、固定官方 frpc 校验、本机配置授权、执行记录及进程管理，不修改生产数据库或旧设备。

首轮实际 CLI 集成失败，日志 `/tmp/cloudnest-g05-agent-native-integration.log`（70.190s）。Agent 心跳版本字符串使用 `/`，不符合既有服务端允许字符，故始终未领取命令。改用 `cloudnest-agent-0.1.0`，并将永久协议错误改为退出而非静默无限重试。第二轮真实 CLI、TLS 服务、隔离 MySQL/Redis 和官方 frpc/frps 完成三种隧道、reload、stop/start、正常 Agent 重启、frps 重连与恶意配置拒绝，日志 `/tmp/cloudnest-g05-agent-native-integration-v2.log`，测试 22.36s、包 24.215s。

后续新增“未完成租约失效关闭意图”测试首次断言失败，`/tmp/cloudnest-g05-agent-final-native.log` 与 `/tmp/cloudnest-g05-agent-final-check.log` 保留失败。原因是测试把 JSON 再次解码到已有非零对象，已省略的 pending 字段保留旧值；磁盘记录和执行器状态正确。改为读取到新的零值对象，未改变协议或放宽断言。

最终使用新下载并验证归档的 `scripts/test-agent-native.sh` 在 Darwin arm64 完整通过：**9 项 Agent 顶层 race 测试**（3.973s）和 **1 项实际 CLI/后端/隧道 race 集成**（测试 22.19s，包 24.147s），零跳过。日志 `/tmp/cloudnest-g05-agent-final-native-v2.log`。最终集成还为 frps 配置真实临时证书并要求 TLS，Agent 使用本机指定 CA 校验 FRP 控制连接；HTTPS 映射客户端独立验证上游证书。原生锁测试使用真实官方 frpc 验证父描述符关闭后拒绝第二 Agent，子进程退出后释放。

最终 `make check test build-macos build-linux` 通过，含 vet、全部普通 race 单元、服务端与 Agent 的 darwin/linux × amd64/arm64 构建，日志 `/tmp/cloudnest-g05-agent-final-check-v2.log`。仓库检查和 diff 检查通过。本批本地未重复前一提交的 250 项普通数据库回归；Linux CI 保留完整原测试并新增 agent-native 作业，具体提交结果另行核验。四目标构建不代表四平台运行验收；本地真实隧道平台为 Darwin arm64。

尚未验证或完成：系统级 SIGKILL/掉电自动接管、长时间离线/休眠、连接级状态/日志、Keychain、本地配置加密及真实公网部署。正常 `ok` 回执只表示本地进程操作，隧道可达性由上述端到端访问另行证明，不能把进程存活推广为所有映射健康。运行方法与边界见 [Agent 文档](FRP-AGENT.md)。

提交前复核让 Agent 退出时传播子进程停止失败，并把响应上限测试改成有效但超限的 JSON。随后九项原生/race Agent 测试再次通过（3.502s，`/tmp/cloudnest-g05-agent-review-check.log`），实际 CLI 三隧道及恢复集成再次通过（测试 22.81s、包 24.988s，`/tmp/cloudnest-g05-agent-review-native.log`），专项 vet 通过。另核对 PR #1/#2 仍开放、#2 的 base 仍为 G00 分支：#1 原基线漏洞检查失败保留，#2 四项 CI 全通过；自定义权限会话例外、随机 JTI 及旧客户端契约测试仍在当前代码中，未重复实现。

## 2026-11-04 G05 Agent 异常退出监督

前一 Agent 提交 `ce89b6bb7d0aab5e6be75671a14eb1a50edb4836` 的 PR `41781004742`、push `41780999783` CI 均全部通过，包括完整后端回归、漏洞扫描和新增 Linux amd64 原生 Agent/隧道测试。

本批新增独立监督进程，通过继承的目录/锁和存活/就绪管道管理官方 frpc。Agent 被 SIGKILL 时，监督进程停止并回收 frpc；监督进程自身被 SIGKILL 时，Agent 明确退出，残留 frpc 的锁拒绝另一个 Agent。没有引入 PID 文件接管、按名称杀进程或远程自定义命令。

真实 CLI 故障测试首版已验证 Agent SIGKILL 后回收并恢复隧道（包 29.681s，`/tmp/cloudnest-g05-supervisor-native.log`）。随后增加监督进程 SIGKILL：验证 Agent 八秒内明确报错退出、残留 frpc 仍持锁，测试只停止提前取得句柄的本夹具子进程，锁释放后再次恢复三种隧道。最终集成通过，测试 27.31s、包 29.217s，日志 `/tmp/cloudnest-g05-supervisor-native-final.log`；仍包含可信 FRP TLS、正常启停/reload、frps 重连和危险配置拒绝。测试没有触碰用户已有的 frpc 进程。

最终 **11 项原生/race Agent 顶层测试**全部通过，包 2.941s，日志 `/tmp/cloudnest-g05-supervisor-native-components.log`，包括新增继承目录/锁不匹配拒绝和监督进程未知退出后拒绝启动。锁保留测试改为占用临时回环端口，不访问固定端口上的已有服务。`make check test build-macos build-linux` 全通过，日志 `/tmp/cloudnest-g05-supervisor-check-final.log`；本地运行平台仍为 Darwin arm64，新提交的 Linux 结果需由对应 CI 验证。

边界：重新运行 Agent 的动作由测试执行，尚未安装系统服务来自动重启 Agent。监督进程自身丢失后的残留恢复、整个进程组同时被强制终止、掉电与休眠尚未全面验收。文件凭据/配置的 Keychain 与本地加密、连接级状态仍未完成，G05 继续进行。

## 2026-11-04 G05 Agent 本机密钥与持久状态（11-05 核验）

前一提交 `6c8d0b5aec43cc65fd8fe0589784714862d77294` 的 PR `41782677910`、push `41782669413` 三个作业均通过，包含 Linux amd64 原生异常退出测试。11-05 复核：PR #2 的 base 仍是 PR #1 的分支，#1 保留原基线漏洞失败，#2 四项检查均通过。

Darwin arm64 使用测试专用临时文件钥匙串，通过真实 Security.framework 验证密钥创建、查找、锁定后拒绝读取、解锁后恢复及已编译 CLI 跨进程迁移（两项，包 5.166s，`/tmp/cloudnest-g05-keychain-cli.log`）。合并运行原生 FRP、Keychain 及 race 测试：17 项顶层用例通过，零跳过，包 10.486s（`/tmp/cloudnest-g05-vault-components-final-v2.log`）。另验证跨 vault/跨文件替换、密文损坏、旧状态迁移重试和禁用 cgo 时明确拒绝 Keychain：专项 race 2.773s、禁用 cgo 0.562s。

真实 CLI/TLS、隔离 MySQL/Redis 和官方 frpc/frps 使用单独的外部密钥文件验证 TCP/HTTP/HTTPS、异常退出及恢复。增加磁盘密文、正常停止后运行配置消失以及使用错误密钥无法启动的断言；通过（用例 27.56s、包 29.865s，`/tmp/cloudnest-g05-vault-native-final.log`）。这项端到端测试没有使用登录钥匙串。`make -C cloudnest_go check test build-macos build-linux` 通过（`/tmp/cloudnest-g05-vault-check-final.log`）；本批未在本地重新运行完整普通数据库套件。

运行中的 frpc 仍需可重复读取的私有配置；停止时删除不能擦除已有快照或备份。探索性 Darwin POSIX 共享内存探针不能按普通文件写入/定位（ENXIO），未用于实现，亦不算产品测试。SEC-010、正式签名后升级的钥匙串访问和生产历史迁移仍待验收。详见 [Agent 本机密钥与恢复](FRP-AGENT-VAULT.md)。

## 2026-11-05 G05 macOS 用户 LaunchAgent 自动恢复

增加 `cloudnest-agent launch-agent --state ...`，从实际二进制位置生成固定参数的用户服务定义。含空格、引号、Unicode 和 XML 特殊字符的路径通过系统 plutil 逐项解析；相对路径、控制字符和非规范路径被拒绝（race，包 1.642s）。生成不会加载服务或读取密钥。部署与卸载步骤见 [Agent 运行指南](FRP-AGENT.md)。

Darwin arm64 首次真实 launchd 测试通过（35.27s，`/tmp/cloudnest-g05-launchd-native.log`）；补充 bootout 后释放状态锁、清理 active.json 的断言，再与原 CLI 三隧道/双故障回归一起执行，均通过：28.47s + 35.24s，包 66.565s（`/tmp/cloudnest-g05-launchd-native-final.log`）。测试使用临时 plist、随机服务标签、已编译 Agent、隔离 MySQL/Redis、实际 TLS、官方 frpc/frps，先确认三个上游可达，再对该临时服务执行 SIGKILL。launchd 自动启动不同 PID 的 Agent，新认证命令完成且 TCP、HTTP、HTTPS 再次实际可用；没有人工重启 Agent，没有在用户启动目录安装产品服务。

`make -C cloudnest_go check test build-macos build-linux` 通过，日志 `/tmp/cloudnest-g05-launchd-check.log`。本地服务集成必须有 macOS 图形登录域和 Docker，显式运行 `scripts/test-integration.sh -tags=integration,frpnative,launchdnative -run '^TestLaunchAgentNativeCrashRecovery$'` 并提供官方二进制目录。GitHub macOS 作业单独检查真实 Keychain 和系统 plist 解析，不等于运行过完整 launchd/数据库集成。未实测用户注销/重新登录、休眠、钥匙串锁定后的无人值守服务、签名更新或 Linux 服务管理。

## 2026-11-05 G05 运行时 FRP token 不落盘

固定版本官方源码确认认证初始化只解析一次文件 token 源，普通配置路径则会重复读取。先以独立真实 frpc/frps 验证继承匿名管道可完成认证，frps 重启后同一 frpc 仍能重连（`/tmp/cloudnest-g05-token-source-probe.log`）。随后接入实际 Agent 和监督进程，固定 fd 4 的源只由本机生成，不放开远端配置中的文件路径或执行能力。

最终 20 项顶层 Agent 普通/原生/真实 Keychain race 用例通过，零跳过，包 6.027s（`/tmp/cloudnest-g05-tokenpipe-components-final.log`）。新增最大长度/Unicode/空 token 原样传递、缓存不含 token、拒绝首尾空白且不产生缓存，以及旧状态遇到无法原样传递的 token 时保持认证命令通道的回归。原先规范化加密状态格式未改，不静默改变历史凭据。

实际 CLI 和 launchd 两项集成均通过（27.79s、35.01s，包 64.772s，`/tmp/cloudnest-g05-tokenpipe-e2e.log`），增加运行中配置只有固定 fd 路径、没有认证 token 的检查。保持三种隧道、reload、Agent/监督进程 SIGKILL、frps 重连和 launchd 自动拉起的真实验证。`make -C cloudnest_go check test build-macos build-linux` 全通过（`/tmp/cloudnest-g05-tokenpipe-check.log`）。

先前 vault 提交 `58d0428` 的两次 CI 中，真实 macOS Keychain、Linux 原生隧道和漏洞扫描分别通过；完整 build-test 尚未结束，随后因较新提交排队而整次取消，不能记为全绿。新提交的完整 CI 需按实际 SHA 单独核验。历史明文备份/生产迁移、实际签名升级和所有连接的实时健康仍未验收。

## 2026-11-05 G05 控制后端停机/重启与运行设备撤销

实际 TLS 服务夹具支持停止、等待已启动进程退出及在同一地址/证书/隔离存储上重新启动。原来的三个真实 TLS 调用方（设备注册轮换、配置脱敏注入、持久命令回执）重新运行全部通过（包 11.364s，`/tmp/cloudnest-g05-restart-helper-regression.log`）；带原生标签的集成 vet 通过。

实际 Agent 隧道测试新增：停止已编译后端并确认连接失败，观察 Agent 的固定网络错误，确认既有三种隧道可达、数据库中新命令仍为 pending，再启动后端并等待命令成功回执。随后在真实隧道运行中撤销该测试设备凭据，要求 Agent 在十秒内报告失败退出、TCP 端口停止监听且状态锁释放。此项通过（35.59s）。与原 launchd 自动恢复测试（35.44s）一起通过，包 73.120s，运行日志 `/tmp/cloudnest-g05-backend-restart-e2e.log`。此次为短时中断，不是长期离线、睡眠或全机掉电测试；所有操作仅针对测试创建的进程与隔离数据库。

`37d1e7c195e1500d76928584b16ff92fee5cc75c` 的 PR `41943203704`、push `41943196762` CI 均四作业全通过。后继 `8a4a7c4` 已核对 Linux 原生 token 管道/隧道、macOS Keychain 和漏洞作业通过，完整后端回归尚需等待该 SHA 的终态。

### CI 上传取消检查点纠正

`8a4a7c423a7036eeac49eba778eb6c0ff7f1aea4` 的 push `41963150571` 全部通过，但 PR `41963154776` 的普通集成在 `TestUploadBodyCancellationInterruptsRateWait` 失败（“canceled rate wait leaked candidate”），其余三个作业通过。失败日志保存为 `/tmp/cloudnest-g05-tokenpipe-ci-failed.log`；不把这次 PR CI 记为成功。

旧测试的 100ms 期限从请求入口开始，可能在 inode 登记前触发，混淆了“已取得候选句柄的限速取消”与“身份尚不确定的登记失败”。后者必须保留文件和预算，既有 `TestTransferUnprovenIntentAndReplacedInodeAreBlocked` 明确要求如此。修改前者，先确认数据库已提交 writing/inode 且磁盘有部分数据，再取消限速等待，仍要求取消后 400ms 内返回 408、释放准入并删除候选。未放宽清理时限或删除未知文件。

另新增真实数据库回调阻塞在 inode 更新之前，等请求期限到达：确定复现 408、intent/inode=0 和保留的文件，证明这是独立的安全边界。上述三个用例各重复八次，24 次全部通过，包 24.648s（`/tmp/cloudnest-g05-cancel-checkpoint-final.log`）；带完整标签的集成 vet 通过。服务端逻辑未更改。

撤销测试进一步要求日志出现固定 HTTP 401 拒绝原因且 active.json 已清理，避免将任意异常退出误认为撤销成功。真实 CLI 全部场景再次通过（用例 35.16s、包 36.996s，`/tmp/cloudnest-g05-revoke-final.log`）。

## 2026-11-05 G05 官方注册状态与持久诊断快照

前一提交 `88d411bfa2f78d7e3d452b37575b0d0a88ab280b` 的 PR `41964277371`、push `41964268639` 均四作业全通过，包含上传取消检查点修正、完整后端回归、Linux 原生与 macOS Keychain 测试。

本批对照固定 0.71.1 源码接入实际代理状态 API。接口同时包含管理写能力，因此仅绑定回环地址，使用每次启动独立的 TLS 身份及随机 Basic 凭据；Agent 只调用状态 GET。TLS 私钥走匿名管道；Basic 凭据在 0600 启动配置中短暂存在，可信 API 读取后删除配置和公共证书。具体边界、升级次序与快照语义见 [注册诊断](FRP-AGENT-DIAGNOSTICS.md)，没有把“已注册”当作上游应用健康。

本机原生/race/Keychain 测试最终 **23 项顶层通过、零跳过**：Agent 包 8.987s、报告协议包 1.531s（`/tmp/cloudnest-g05-diagnostics-review-components.log`）。实际官方 frpc 覆盖没有 FRP 控制连接时不能报告成功、Basic 认证拒绝、回环假冒 TLS 拒绝。协议测试验证固定状态/计数、自相矛盾或额外字段拒绝、规范化时间、回执重启/换租约后不替换原观察。

隔离数据库与真实 CLI 的最终 **14 项集成均通过**，包 115.976s（`/tmp/cloudnest-g05-diagnostics-regression-final.log`）。其中实际 CLI 46.25s、launchd 48.55s，验证 frps 拒绝一个映射后管理端 HTTPS 历史显示 degraded/registered=2/failed=1，恢复后显示三条 registered；其余隧道、异常退出、后端重启、撤销、加密及运行缓存清理断言仍保留。另覆盖已有命令行的列迁移、缺列启动拒绝、跨设备配置、无效/非诊断动作快照、不可变回执、旧无快照回执、单次审计及身份/租约回归。

复核后将 launchd 测试的新进程探测顺序明确为“先实际三隧道访问，再断言 registered 快照”，防止把正常的注册中状态误当作测试失败；单独再次通过（48.74s、包 50.731s，`/tmp/cloudnest-g05-diagnostics-launchd-review.log`）。进一步确认监督进程状态不明时只报告 unavailable，并保留启动失败与清理错误；专项 race 再次通过（Agent 2.827s、报告协议 2.168s，`/tmp/cloudnest-g05-diagnostics-final-review.log`）。

`make -C cloudnest_go check test build-macos build-linux` 全通过（`/tmp/cloudnest-g05-diagnostics-review-check.log`），包含普通 race/vet 及四目标服务端/Agent 构建。新增数据库列只在隔离测试库上迁移；新提交的完整远端 CI 需按 SHA 独立核验。未宣称逐映射实时流、上游应用健康、长期离线/休眠或生产升级已验收。

## 2026-11-06 G05 映射并发与预留

复核 PR #1/#2 仍为 OPEN，#2 的 base 仍为 `codex/g00-audit-baseline`。#1 `4462b74` 两次构建成功、两次原漏洞基线失败；#2 `588a187` 四项检查全部成功。当前代码保留自定义权限下的 me/logout、独立随机 JTI、多会话注销和客户端契约回归；本批没有重新开发 G01。

诊断提交 `e0da206` 的 push `41999443725` 四项成功。PR `41999454355` 初次 native job 在下载固定官方 FRP 时连续 HTTP 504、curl 退出 22，尚未执行 native 测试，其余三项成功；失败日志保留于 `/tmp/cloudnest-g05-diagnostics-ci-failed.log`。仅重跑失败任务，attempt 2 四项全部成功。没有通过删除测试或替换官方二进制来掩盖失败。

映射首轮六项顶层 race 集成通过（10.107s，`/tmp/cloudnest-g05-mapping-regression.log`），包括 24 并发自动分配、24 并发规范域名竞争、跨用户真实 HTTP 相同端口竞争、1000 端口耗尽和空位复用、数据库直接写约束、事务审计故障、三个设备归属读取/加锁交错场景及历史重复数据迁移保留。开发验证曾发现 MySQL 将 SUBSTRING 表达式保存为 SUBSTR，以及域名规范化双重去前缀错误；已修复实现并保留严格校验/非法输入断言，未绕过 schema 验证。

完整回归与最终复核结果见下文。本批边界见 [映射协议](FRP-MAPPING-RESERVATIONS.md)。

首次完整套件在 238 项顶层用例通过后触发六分钟总看门狗，`TestTreeCyclesDepthAndOverlappingRootsFail` 刚开始（0s），没有业务断言失败；包退出 363.134s，日志 `/tmp/cloudnest-g05-mapping-full.log` 保留为**未通过**。当前普通套件共 260 项，已将隔离脚本的套件看门狗从 6m 调整为 8m，以容纳新增集成与每夹具 schema 校验。单项取消、锁等待、网络与资源释放断言没有延长；完整重跑另记结果，不将此超时计为成功。

最终映射专项加真实 Agent CLI 共九项顶层 race 集成通过、零跳过（60.098s，`/tmp/cloudnest-g05-mapping-native-review.log`）。八项映射测试追加锁等待取消、删除释放、更新冲突、同名生成列篡改拒绝及审计自身 1062 错误不能冒充映射冲突。第九项使用固定官方 frpc/frps 和实际编译后端/Agent，验证三隧道、重连、重启、诊断及撤销链路在新 schema 下仍通过。

`make -C cloudnest_go check test build-macos build-linux` 全通过（`/tmp/cloudnest-g05-mapping-check-final.log`），包括普通 race/vet、四目标服务端/Agent 构建；审计错误分类最后调整后四个受影响包 race 再次通过（`/tmp/cloudnest-g05-mapping-review-unit.log`），integration-tag vet、仓库检查及补丁格式检查通过。

最终完整普通 race 集成 **260 项全部通过，零跳过**（412.869s，`/tmp/cloudnest-g05-mapping-full-final.log`）。包含原 G01 自定义会话权限、独立登录/注销和客户端 API 边界，以及文件/传输/身份/持久命令/诊断与本批八项映射测试。脚本退出 0，随后确认无残留的隔离测试容器。最终提交的远端 CI 仍按其 SHA 单独核验；本地通过不替代远端结果，也不表示 G05 或全项目完成。

## 2026-11-06 G05 设备退役与历史保留

上一映射提交 `33a0eb3727579e5eed78495a453014a2737929ff` 的 PR `42143136276`、push `42143128855` 四项检查均全部成功。G00/G01 与 PR #1/#2 状态沿用上节复核，没有合并操作。

设备首轮定向 race 集成 15 项全部通过（22.992s，`/tmp/cloudnest-g05-retirement-targeted.log`）：五项新增设备用例、八项映射用例、两项身份/最低权限 schema 校验。覆盖历史/预留保留、过期身份拒绝、未完成命令取消、审计故障完全回滚、设备更新/退役归属加锁交错、旧结构升级、v1 例程保留及新触发器篡改拒绝。

真实官方 frpc/frps、实际编译后端/Agent 的两项场景分别通过：原凭据撤销 47.88s，新增设备退役 47.75s；两者都保留 TCP/HTTP/HTTPS、重启、重连、后端停机恢复和诊断验证，并在最终撤销/退役后要求真实 HTTP 401、Agent 非成功退出、TCP 隧道关闭、单例锁释放和运行配置消失。连同六项设备测试共八项顶层 race 集成通过、零跳过（106.138s，`/tmp/cloudnest-g05-retirement-native.log`）。CI 的官方 FRP 脚本现分别运行两种退出场景。

`make -C cloudnest_go check test build-macos build-linux` 全通过（`/tmp/cloudnest-g05-retirement-check.log`）。最终响应明确标记 retired/reservations_retained 后，四个受影响包的 race 与带 integration/frpnative 的 vet 单独复核，记录于 `/tmp/cloudnest-g05-retirement-final-review.log`。完整回归和最后 schema 默认值复核另记，不用专项结果替代全部验收。

退役主体完整普通 race 集成 **266 项全部通过，零跳过**（443.983s，`/tmp/cloudnest-g05-retirement-full.log`）。最后另外收紧了退役列必须无默认表达式/自动更新行为的启动检查：初次两项专项中的故障注入 DDL 使用了 MySQL 不接受的 SET DEFAULT 函数语法，在注入前退出，日志 `/tmp/cloudnest-g05-retirement-schema-final.log` 保留为未通过；已改为 MODIFY COLUMN 的等价故障注入，不修改生产行为或放松校验。更正后专项结果另记。完整回归与最后 schema 专项的范围分开记录。

更正故障注入语法后的两项最终 schema race 复核全部通过（7.248s，`/tmp/cloudnest-g05-retirement-schema-corrected.log`），实际验证自动退役默认值拒绝、无 DDL/TRIGGER 权限的运行账号校验、旧例程保留、新列迁移、缺失/篡改触发器拒绝及重复迁移保留退役状态。没有剩余测试进程或隔离容器；最终提交 CI 按新 SHA 单独核验。

## 2026-11-07 G05 服务器身份、策略版本与托管配置

退役提交 `2bb27577fed4f6c22e21409b274e4e2ee5d420fd` 的 PR `42172431560`、push `42172425352` 四个作业均全部成功。按用户最新要求，G01/G02 两份正式 Review 未读取，保留到整个 Goal 完成后处理，见 [延后审查记录](DEFERRED-REVIEWS.md)。

服务器策略/信封单元及相关仓储/schema 的 race 检查通过（`/tmp/cloudnest-g05-server-unit.log`）。首轮集成编译发现测试构造器遗漏 Redis 参数，未执行用例，日志 `/tmp/cloudnest-g05-server-targeted.log` 保留为失败；修正夹具后五项服务器定向 race 集成全部通过（11.216s，`/tmp/cloudnest-g05-server-targeted-fixed.log`）。覆盖 TLS/所有者隔离/无秘密响应、八并发 CAS 仅一个成功、规范端点唯一、审计 1062 不能冒充业务冲突、生成策略/回滚/设备转移、托管配置关联认证、两类历史密钥轮换、schema 漂移拒绝和旧明文不擅自关联。

真实 Agent 测试现通过实际后端 HTTPS 创建服务器、保存固定版本的生成配置，再使用官方 0.71.1 frpc/frps 访问三种上游。首轮原撤销场景通过（49.51s）；第二场景在建映射时被前一夹具遗留的 `example.com` 全局预留拒绝，未进入隧道验收。该轮六项服务器专项也通过，但整轮为失败（64.214s，`/tmp/cloudnest-g05-server-native.log`）。已增加仅针对各自临时设备的映射清理，保留产品唯一约束、退役保留语义及原真实连接断言。重跑结果另记。

`make -C cloudnest_go check test build-macos build-linux` 全部通过（`/tmp/cloudnest-g05-server-check.log`）：普通 race/vet 和四目标服务端/Agent 构建。带 integration/frpnative 的 vet、仓库卫生与 diff 检查通过。后续全部回归以最终结果为准，不用这些定向结果代替整体 Goal 验收。

清理修正后的真实 Agent 与服务器专项 **8 项顶层 race 集成全部通过，零跳过**（105.088s，`/tmp/cloudnest-g05-server-native-fixed.log`）；凭据撤销场景 47.83s、设备退役场景 48.64s，均由新服务器 API 生成配置后完成原三隧道/诊断/故障恢复/认证退出链路。新服务器快照篡改和轮换审计故障用例同时通过；未削弱任何唯一约束或退役保留断言。最后区分部署权限冲突与真实数据库错误后，受影响包 race 和带原生标签的 vet 另行复核通过。

服务器管理批次完整普通 race 集成 **272 项顶层全部通过，零跳过**（415.733s，`/tmp/cloudnest-g05-server-full.log`），进程最终退出 0，2026-11-09 恢复任务后再次核验终态。覆盖已有 G01 安全/客户端契约、文件与传输、设备/命令/退役及本批服务器测试。服务器级端口命名空间、运行配置占用和其余里程碑仍未完成；没有据此完成整个 Goal。新提交的远端 CI 单独跟踪。

## 2026-11-09 G05 清除恢复配置与排他命令

上一服务器管理提交 `80fdb6adcac2d86261d658e4684208cba4808c98` 的 PR `42540614490`、push `42540606874` 均四作业全部成功，包含普通/网络集成、Linux 真实 Agent、macOS Keychain 及漏洞扫描。PR #1/#2 仍 OPEN，#2 base 仍为 `codex/g00-audit-baseline`；G01 四项检查通过。仅查询分支与 checks，未读取用户指定延后的正式 Review。

本批增加 `forget_config`，区分停止进程和清除可再次启动的恢复配置。单元 race 检查通过（Agent 3.037s，`/tmp/cloudnest-g05-forget-unit.log`），新增用例实际断开回执连接，检查发出成功回执前磁盘状态已清空、重建 Runner 只重发一次持久结果、start/reload 不恢复旧配置，以及失去租约时不伪造清除结果。

两项排他队列 race 集成与两项真实 Agent 场景 **4 项顶层全部通过，零跳过**（125.816s，`/tmp/cloudnest-g05-forget-native.log`）。队列覆盖版本/心跳新鲜度、pending/leased 排他、同请求 ID 重试、重复回执单次审计、12 并发只有一个成功及审计失败不提交。原生撤销场景 61.56s、退役场景 60.17s：通过真正的 HTTPS 所有者 API 发出 forget，验证真实端口关闭、解密当前 Agent 状态无恢复配置、重启后 start/reload 拒绝及 diagnose 的配置 ID 为零；新部署后三条隧道重新可达。全部原先故障/恢复/退出断言保留。

`make -C cloudnest_go check test build-macos build-linux` 全部通过（`/tmp/cloudnest-g05-forget-check.log`），进程退出 0。设备/FRP 全部相关集成和最终 CI 另记结果；本批没有放宽全局唯一约束或宣称自动端口释放。

最终全部设备身份、持久命令、配置/映射/服务器相关 race 集成 **35 项顶层全部通过，零跳过**（48.095s，`/tmp/cloudnest-g05-forget-regression.log`），脚本退出 0。带 integration/frpnative 的 vet、仓库检查和补丁格式检查通过。全后端普通/网络回归由新提交的 CI 执行，按 SHA 独立核验。


## 2026-11-12 G05 运行资源占用与清除回执

上一批 `50ac977d416823487ee8ba2bdb63462610ad930c` 已按精确 SHA 核验：PR `42542622909`、push `42542617091` 均为 success，四项 build-test、agent-native、agent-keychain、vulnerabilities 全部通过。本次只查询运行状态/任务，没有读取用户指定延后的 G01/G02 Review。

本批增加七项资源占用集成用例。最终 Agent/FRP 定向 race **42 项通过、零跳过（72.400s）**，日志 `/tmp/cloudnest-g05-reservation-regression-fixed.log`。验证部署入队及审计原子登记、删除/修改映射后的端口与域名保留、HTTP/HTTPS 独立资源、普通 stop/失败/超时/退役/删除配置不释放、新身份代次不能清旧占用、并发部署只允许一个取得相同资源、首次 forget 回执/审计原子释放及旧回执重放不影响后来部署；还覆盖 TLS/归属/脱敏、结构漂移、unknown 历史回填和幂等重跑。

官方固定 FRP 0.71.1 归档重新下载并验证 SHA-256 后，`scripts/test-agent-native.sh` 实际通过：Agent 单元/原生进程 **22 项、5.495s**，两项实际 Agent CLI/后端/frpc/frps 集成 **122.934s**（60.98s、60.02s），均零跳过。两个场景都包含三种隧道到达上游、stop 后运行占用保留、forget 后真实端口关闭与账本清空、重启 start/reload 拒绝、重新部署恢复三条隧道并重新登记，以及原有 SIGKILL/监督进程丢失/后端重启/凭据撤销或设备退役验证。日志 `/tmp/cloudnest-g05-reservation-native.log` 的最终消息明确包含 runtime resource retention/forget/reacquisition。

前一轮合并标签回归失败 **77.025s**：两项原生用例因旧临时目录中的 frpc 已不存在而被官方摘要校验拒绝；一项服务器回滚测试以普通字符串充当配置，严格资源解析将其记为 unknown 后正确阻止其与其他映射并存。现重新获取已验证官方包，并让该回滚测试调用正式配置生成器；没有放宽校验、占用约束或原来的回滚/授权/轮换断言。失败日志 `/tmp/cloudnest-g05-reservation-regression.log` 保留。早期编译还发现共享类型移动后遗漏 proxy 别名，已修正，见 `/tmp/cloudnest-g05-reservation-compile.log`。这些失败不计为验收通过。

最终源码 `make check test build-macos build-linux` 通过，覆盖 vet、全部 race 单元、服务端与 Agent 的 Darwin/Linux × amd64/arm64 构建；标签 integration,frpnative 的 vet、仓库与 diff 检查通过。日志 `/tmp/cloudnest-g05-reservation-check.log`。本地测试全部使用新 disposable MySQL/Redis、临时目录和测试自己的进程，未迁移生产库。

最终全量普通集成 **281 项 race 通过、零跳过（473.974s）**，没有失败或数据竞争，原八分钟总期限及逐操作期限不变。日志 `/tmp/cloudnest-g05-reservation-full.log`；运行结束无剩余 cloudnest.test 容器。本批仍保留全局映射唯一性；服务器分区索引草稿没有进入实现。旧配置回填为 unknown 且新身份不能自动清除，受控历史对账和升级演练未完成，见 [FRP-RUNTIME-RESERVATIONS](FRP-RUNTIME-RESERVATIONS.md)。G05 和整个 Goal 继续进行。


## 2026-11-12 Go 标准库安全更新

运行资源提交 `cef1bce3103b296c7e3bea205b14db8faf2b4293` 的 PR `43168756267` 和 push `43168750114` 均是 **failure**：build-test、agent-native、agent-keychain 三项通过，vulnerabilities 失败。失败原因是 Go 1.26.10 标准库的 GO-2026-6859（net/http MaxBytesReader 并发响应头问题），扫描器指出修复版本为 1.26.11；没有重跑旧提交来隐藏这个结果。

`cloudnest_go/go.mod` 最低版本现更新至 Go 1.26.11，CI 继续从该文件选择工具链。官方 [Go 发布记录](https://go.dev/doc/devel/release#go1.26.11) 记录该版本于 2026-11-10 发布并含 net/http 安全修复。没有关闭或放宽漏洞检查。

本地实际工具链为 go1.26.11 darwin/arm64，漏洞扫描 **0 个可达漏洞**（另有三个仅位于所需模块、当前调用路径不可达的告警），`make check test` 的 vet/build/race 单元均通过。原始记录为 `/tmp/cloudnest-go12611-version.log`、`/tmp/cloudnest-go12611-vuln.log`、`/tmp/cloudnest-go12611-check.log`。此处不把上一版 Go 1.26.10 的全量集成计为新版工具链的全量验收；新提交的远端 CI 单独核验。

## 2026-11-13 G05 服务器作用域与公网验收（进行中）

工具链修复提交 `843180f3582ff7d14663d256fb9386abc302b087` 的 PR `43237919993`、push `43237905382` 已按精确 SHA 核验为 success，build-test、agent-native、agent-keychain、vulnerabilities 四项全部成功。

最终映射/作用域/运行资源专项 **20 项顶层 race 通过、零跳过（45.551s）**，日志 `/tmp/cloudnest-g05-scope-final-targeted.log`。新增五项作用域测试验证不同服务器复用资源、全局零作用域与所有服务器重叠、管理员不能混用跨用户服务器、策略与协议切换、分区账本清除、并发全局/分区竞争，以及缺少 server_id 的旧表真实升级后保持原记录与原文、重复迁移、非唯一索引漂移拒绝。早期迁移用例误把数据库填充的创建时间与插入前零值比较而失败；已改为升级前读取真实历史行，保持全部保留断言，失败记录 `/tmp/cloudnest-g05-scope-migration.log` 不计为通过。此前口头专项计数有误，以此处实际日志的 20 项顶层用例为准。

`make check test build-macos build-linux` 通过（`/tmp/cloudnest-g05-scope-check.log`），包含 vet、race 单元及 Darwin/Linux × amd64/arm64 服务端/Agent 构建。固定官方 FRP 0.71.1 原生测试 **22 项 Agent 用例通过（5.331s）**；实际三隧道的 CLI 撤销和退役两项集成通过（59.99s、59.87s，包 121.718s），日志 `/tmp/cloudnest-g05-scope-native.log`。这两项已改用正值 server_id 创建映射，全部原有重启、故障恢复、诊断、资源保留/释放断言保留。

公网测试使用操作者的独立 Ubuntu frps 及本机私有目录中的同一 CA/token。设置 IP DIRECT 后控制 TLS 验证成功。第一次探测曾误把 TUN 接受本地 TCP socket 当作远端端口已监听，未部署即失败（`/tmp/cloudnest-g05-public-first.log`）；现以 TLS 认证、真实注册和随机上游响应为证据，未放宽证书校验。

北京时间 10:31 开始的 Agent 公网验收部署回执成功但 TCP 随机响应失败（40.46s，`/tmp/cloudnest-g05-public-direct.log`）；10:33 紧跟部署的 diagnose 返回 diagnostic_failed（18.72s，`/tmp/cloudnest-g05-public-diagnostic.log`）。早期注册快照现仅作为诊断，数据探测后仍须断言三个代理全部 registered。操作者提供的服务器 UTC 日志确认两次 `device_1_map_1` 均为 `port already used`（02:31:16.523、02:33:51.738）；10:35 独立官方 frpc 成功登录后注册 TCP 20080 也被相同原因拒绝。操作者此前手工 frpc 0.71.0 已注册同一测试端口。正在等待释放该手工测试映射后重跑，不能把手工连通或本地原生验收计作公网完整验收。详细运行与边界见 [公网验收说明](FRP-PUBLIC-ACCEPTANCE.md)。

本批首次完整普通 race 回归在 **275 项顶层通过后触发八分钟套件看门狗**，包 480.804s，日志 `/tmp/cloudnest-g05-scope-full.log` 保留为失败。触发时跨实例上传暂停测试运行 17s，仍处于其原有 27s 单项等待限额内，未有业务断言失败；这不计作完整通过。新增用例后普通套件为 286 项，套件期限改为十分钟；逐操作取消、资源租约、网络和单项超时全部不变。最终完整验收由新提交 CI 独立核验。

公网释放端口后的第一轮三代理均 registered，但使用 example.com Host 的 TCP 请求等待响应头超时（42.52s，`/tmp/cloudnest-g05-public-released.log`）。分开探测后，TCP 使用 IP Host 与 HTTPS 使用 example.com SNI 均通过随机响应校验；HTTP 的 example.com Host 仍超时（43.53s，`/tmp/cloudnest-g05-public-routes.log`）。正在以 IP 作为 HTTP 虚拟主机作对照，不能把这些部分结果记作完整验收，也未确定 HTTP 域名路径超时的最终原因。

最终公网 IP 虚拟主机对照 **完整通过（74.39s，包 76.431s）**，日志 `/tmp/cloudnest-g05-public-iphost.log`。真实 Agent 0.3.0 + 官方 frpc 0.71.1 经 HTTPS 管理接口部署到操作者的独立 frps：TCP 20080、HTTP 18080（Host 为测试 IP）、HTTPS 18443（example.com SNI 且校验上游证书）均返回本轮随机 nonce。stop/start、正常 Agent 重启、forget 后三种上游响应消失且控制 TLS 仍可认证、账本 3→0、重启 start/reload 拒绝旧配置、重新部署三隧道及再次清除全部通过。未修改正式 frpc/frps 或远端配置。example.com 纯 HTTP 路径超时仍单独开放，不能宣称真实 DNS/所有代理配置已通过。

受全量套件看门狗中断的上传暂停/恢复相关四项顶层 race 补测通过（28.314s，`/tmp/cloudnest-g05-scope-timeout-tail.log`），包含原有跨实例 27s 取消界限；不以补测替代新提交完整 CI。带全部三种测试标签的 vet、脚本语法、仓库卫生和补丁格式检查通过。

提交 `57c38b62b990368709e8346c068e4dd31cec2309` 的 PR `43354306624` 和 push `43354300132` 四项 CI 均成功。PR 日志确认完整普通 race 集成 376.724s、独立网络集成 97.765s，覆盖新旧映射迁移。此前本地总期限超时保留原记录。

G05 历史占用维护命令的 8 项 race 集成通过（16.737s，`/tmp/cloudnest-g05-reconciliation-final.log`）。覆盖旧账本加列且保留 ID/有效状态、拒绝仍可领取旧 JWT 命令的设备、拒绝当前凭据代次、审计故障回滚、重复确认及恢复分配。`make check test`、带 integration/frpnative/frppublic 标签的 vet、仓库卫生和补丁格式检查通过。所有写入均限于临时测试库。

G05 旧版升级演练使用 `50ac977d416823487ee8ba2bdb63462610ad930c` 编译的真实旧服务端在 disposable MySQL 创建结构，再执行当前 `migrate` 和对账 CLI。首次运行在最后新部署时被夹具留在队列中的 `forget_config` 排他屏障正确拒绝（`/tmp/cloudnest-g05-real-upgrade.log`）；修正夹具通过真实回执结束保留命令，屏障规则保持原样。最终演练通过（5.47s，包 7.315s，`/tmp/cloudnest-g05-real-upgrade-fixed.log`）。验证重复迁移、旧映射、密文逐字节保留且可解密、旧身份心跳、启动类命令取消/其他命令继续完成、保留账本以及对账后新部署。

补充旧租约与新占用断言后，同一真实旧版升级演练再次通过（4.61s，包 6.427s，`/tmp/cloudnest-g05-real-upgrade-final.log`）。旧启动类命令的成功回执被拒绝，重新入队的部署生成 TCP 占用。8 项运行占用 race 专项通过（14.640s，`/tmp/cloudnest-g05-upgrade-reservations.log`），覆盖已升级库中仍有未结束启动命令时拒绝对账。`make check test`、升级标签 vet、脚本语法和补丁检查通过。

G05 Linux 用户服务增加 `systemd-unit` 及临时服务验收。路径转义/非法路径测试、`make check test build-linux`、Linux amd64 专项集成编译及脚本语法通过（`/tmp/cloudnest-g05-systemd-check.log`）。本机是 Darwin，systemd 运行验证由新提交的 Ubuntu CI 执行。

G05 旧协议离线判定改用服务端接收时间，保留状态字段和七天缓存。旧协议超时、未来时间、坏时间、恢复上报和主动离线与现有 Agent 心跳/身份、退役行为的 3 项 race 集成通过（8.329s，`/tmp/cloudnest-g05-heartbeat-final.log`）。

补齐旧设备停用检查后，同三项 race 集成再次通过（9.006s，`/tmp/cloudnest-g05-heartbeat-disabled.log`）。停用后状态立即离线，旧上报和领命令被拒绝。

Ubuntu push `43393865932` 的 agent-native 日志记录 systemd 将 Agent PID 11239 替换为 11338，三条隧道与诊断回执恢复。测试随后在重复停止已经卸载的临时服务时退出 5，整项记为失败。清理现分开停止和取消链接，并跳过已成功完成的停止操作。修正后的真实 Linux 验收由新提交执行。

修正后提交 `715a21f906393846361e954f090eee68884d15e7` 的 Ubuntu push `43394682540` 通过 agent-native。日志记录 systemd 将 Agent PID 11692 替换为 11790，三条隧道和诊断回执恢复。测试随后确认停止服务后状态锁释放、运行缓存清除和 TCP 端口关闭，并完成临时 unit 清理（60.35s，包 61.384s）。两项前台真实 Agent 集成也通过（145.756s）。

逐条诊断的 512 项快照、不可变回执和旧 schema 专项通过（4.453s，`/tmp/cloudnest-g05-proxy-status-receipt.log`），心跳能力协商与大小、位序、非法编码等 race 测试通过。初次本地两项真实 Agent 测试在能力协商改动前已开始编译后端，覆盖逐条结果提取和回执读取（131.377s，`/tmp/cloudnest-g05-proxy-status-native.log`）。最终版本另外重跑。

包含心跳能力协商的最终版本，22 项 Agent 单元/原生进程测试通过（5.717s），两项真实 Agent/后端/frpc/frps 场景通过（包 124.250s，`/tmp/cloudnest-g05-proxy-status-native-final.log`）。真实注册拒绝的逐条状态经管理端历史读取，凭据撤销与设备退役仍关闭隧道。构建、普通 race 单元、带升级/原生标签的 vet、Linux systemd 专项编译及仓库检查通过。前一提交 `715a21f` 的完整 PR CI `43394693046` 已成功。

逐条诊断映射 ID 关联的两项隔离 MySQL race 集成通过（5.169s，`/tmp/cloudnest-g05-mapping-diagnostics.log`）。原配置使用的映射删除并复用端口后，历史仍关联原 ID。跨设备名称省略映射 ID，无密钥时仍可读取汇总快照。构建、普通 race 单元和带集成标签的 vet 通过。真实 Agent 场景新增 HTTPS 历史中的 ID/状态断言。

正式 HTTPS 命令历史关联验证通过。两项本地真实 Agent 集成共 124.570s（61.47s、61.08s），包含 frps 拒绝 TCP 时返回对应映射 ID 和 failed、其余两条 registered，以及凭据撤销和退役后的隧道关闭。原生 Agent 测试包 5.540s，记录于 `/tmp/cloudnest-g05-mapping-diagnostics-native.log`。

逐条诊断映射关联提交 `4a43208` 的 PR `43396704049` 与 push `43396695833` 四项 CI 均通过。自动运行采样的 3 项隔离集成通过（11.620s），覆盖 HTTPS 状态读取、过期隐藏、轮换清除、无效配置归属和旧协议回归。官方 frpc 的两项真实 Agent 集成通过（147.631s），包括普通心跳自动发布三条已注册状态、凭据撤销和设备退役。旧版升级首轮因夹具用新版 enrollment 写入旧表而失败，改用旧结构写入隔离凭据后通过（6.386s），验证现有凭据及配置可发布和读取新快照。`make check test`、旧后端回退的心跳重试和带标签 vet 通过。日志分别为 `/tmp/cloudnest-g05-runtime-heartbeat.log`、`/tmp/cloudnest-g05-runtime-native.log`、`/tmp/cloudnest-g05-runtime-upgrade-final.log`。

自动采样的映射 ID 关联由手动诊断共用原版本解析规则。两项隔离集成通过（5.162s，`/tmp/cloudnest-g05-runtime-mapping-ids.log`），覆盖复用端口、跨用户拒绝和缺少密钥。最终真实 Agent 验收通过（145.912s，`/tmp/cloudnest-g05-runtime-mapping-native.log`）：普通心跳在 HTTPS 状态接口发布三条正确的映射 ID 和 registered，撤销及退役后隧道关闭。Agent 原生包、`make check test` 和带标签 vet 通过。

自动采样加入逐条本地 TCP 状态。race 单元覆盖可连接/拒绝/未授权端口、取消、512 条样本往返及命令回执禁止携带心跳字段。3 项隔离集成通过（9.640s，`/tmp/cloudnest-g05-upstream-integration-final.log`），包括已注册但上游不可达、运行列从 512 扩到 640 且已有样本保留。真实旧版升级演练通过（7.077s，`/tmp/cloudnest-g05-upstream-upgrade.log`）。两项真实 Agent 场景通过（147.153s，`/tmp/cloudnest-g05-upstream-native.log`），状态接口返回三条映射的注册与本地 TCP 状态。TCP 探测关闭连接时，HTTPS 上游夹具可记录握手 EOF。 `make check test` 和带集成标签的 vet 通过。

## 2026-11-14 G06 组合后端与分享审计

G06 的组合基线同时保留 G04 的 AI worker 与 G05 的 TLS、Agent 和 Schema 检查。隔离 MySQL/Redis 下 6 项专项 **通过（17.430s）**：Agent TLS 与命令回执、AI 关键词降级及跨用户隔离、AI 来源字段显式迁移、FRP 作用域历史迁移和漂移拒绝、分享者撤权，以及分享审计。分享专项通过真实 MySQL 触发器模拟审计写入故障，验证创建无残留、撤销失败后原链接仍有效、成功变更只有一条对应审计，操作日志与 HTTP 访问日志均未写入分享码。日志 `/tmp/cloudnest-g06-cross-feature-20261114.log`。旧日志保留；网关和反向代理日志不在本测试范围。提取码、访问次数限制和协作角色矩阵尚未完成。

组合工作树的 `make -C cloudnest_go check test` 也已通过，包含编译、vet、race 单元测试及原有 blob 测试。日志 `/tmp/cloudnest-g06-share-check-20261114.log`。

G06 公开分享新增 HTTPS 提取码、下载上限和跨链接限流。11 项 MySQL/Redis 集成回归通过（22.524s，race 开启），包括 8 路并发争用最后一次额度、304/416 不扣减、目录 ZIP、旧链接迁移、撤销、过期、回收和下载策略。Go 构建、vet、race 单元测试和仓库检查均通过。日志为 `/tmp/cloudnest-g06-share-and-gc-verified.log`。前一版远端运行 43540231935 的回收测试与分享审计使用相同文件内容，导致全局去重后引用仍存在。两项测试现使用独立内容，原回收断言已在同一数据库的组合回归中通过。首轮迁移测试发现哈希列缺少空默认值，已修正并重新验证。接口和升级步骤见 [G06 公开分享](G06-PUBLIC-SHARES.md)。

## 2026-11-14 G06 Live Photo 绑定

隔离 MySQL/Redis 下 7 项组合回归通过（25.758s，race 开启）。三个 Live Photo 用例验证了 8 路并发只生成一条绑定、双源读写权限、上传与批量自动配对、审计回滚、软删除清除绑定和保留历史数据的显式迁移。同轮验证了三项真实 FRP TLS API 和受保护分享。日志为 `/tmp/cloudnest-g06-live-photo-final-20261114.log`。本地 Go 检查和仓库检查通过。

前一提交 `ed0df5d` 的本地全量回归有三个 FRP 实际服务测试在就绪前退出，另有一项 GC CLI 退出。FRP 三项随后在独立库与本轮组合回归均通过，首次失败原因仍需全量复跑确认。已在测试进程退出时保留标准错误。见 [Live Photo 接口与迁移说明](G06-LIVE-PHOTO.md)。

## 2026-11-14 G06 设置与审计

3 项隔离 MySQL/Redis 集成回归通过（5.118s，race 开启）。验证管理员权限、批量重复键拒绝、AI 与普通设置使用同一允许列表和数值校验、普通用户只读取公开配置，以及全局、AI 和个人时段三条写入路径的审计失败回滚。新审计记录只包含设置键，不保存值或描述。日志为 `/tmp/cloudnest-g06-settings-20261114.log`。旧记录保持原样。

## 2026-11-14 G06 空间成员与文件授权

3 项隔离 MySQL/Redis API 回归通过。覆盖空间管理员的委派边界、所有者不可由成员接口改派、撤权后旧会话失去管理权、角色变更审计失败回滚、文件写权限禁止转授权，以及文件撤权在审计失败时保留原授权。日志为 `/tmp/cloudnest-g06-collaboration-final-20261114.log`。空间角色到文件 CRUD 的继承仍是待办。

## 2026-11-14 G06 空间文件与写入审计

提交 `15db565` 的固定源码完成 Go 构建、vet、race 单测及 31 项专项集成（67.836s）。覆盖新空间角色读写、编辑者降级与撤权、版本来源限制、目录 ZIP、检索和旧空间迁移。上一轮 `6e2c879` 本地全量混入随后编辑的源码，导致子进程的编译与测试库结构不一致。该提交独立的 GitHub push CI 43542811183 通过。后续子进程验收使用已提交的固定源码副本。

文件建目录、重命名、移动、复制、软删除和恢复现在与审计一起提交。批量删除继续逐项处理，每个成功项目保留独立审计。6 项集成回归通过（11.806s），其中故障注入覆盖上述六类写入。

## 2026-11-19 G07 原生 macOS 会话

提交 5ff84a3 的 macOS CI 44639630078 在 macOS 26.7.2 / Xcode 26.6 和 macOS 27.0.1 / Xcode 27.1 均通过基础 Swift 回归、独立 Keychain 往返和默认/自定义权限两种真实 Go HTTPS 会话场景。两台均完成 Universal Release、临时签名和 arm64/x86_64 检查。TLS/重定向及临时服务边界见 [G07 记录](G07-MACOS-FOUNDATION.md)，GUI 运行验收继续推进。

## 2026-11-20 UTC G08 原生文件与可恢复传输

提交 a892b1c 的 macOS CI 44647503610 在 macOS 26.7.2 / Xcode 26.6 和 macOS 27.0.1 / Xcode 27.1 均通过基础 Swift 回归、真实 HTTPS Go/MySQL/Redis 联调、Universal Release 与签名/双架构检查。新增覆盖分片摘要与源变化、下载身份与前缀篡改、检查点锁/恢复、发布重试与同名保留、未确认 Data 块取消、真实上传/下载暂停与队列重建、未确认后缀截断、预览准备、目录 ZIP、空文件、取消，以及移动/复制自动重名和跨用户拒绝。

真实传输用例约 18.01s/18.23s，旧逐字节版本 602ea2e 为 168s/159s；两批场景数量不同，范围和剩余异常恢复/大文件/RSS/GUI 验收见 [G08 记录](G08-MACOS-FILES.md)。本机原生登录表单的密码遮蔽/清空及非 HTTPS 提示已通过实际 UI 操作确认。


## 原生权限与真实网络中断

手动夹具额外设置 CLOUDNEST_NATIVE_UI_PERMISSION_ADMIN=1、CLOUDNEST_NATIVE_UI_SLOW_TRANSFERS=1，在私有目录创建 trace-downloads 观察实际响应；interrupt-next-download 只让下一次下载正文在 5 MiB 后中断。真实管理 API 撤回/恢复和会话注销均使用合成账户。夹具/故障机制不进入生产服务。新测试 TestMacOSNativeUIInterruptsActualHTTP 验证真实 HTTP 206 的半截正文/UnexpectedEOF 和 ResponseController 透传，已接入默认 macOS 运行器；本地 wire/race 1.690s、完整 10+1 真实联调及新 Go 测试 78.015s 通过。最终 GUI 的改名/列表/下载/上传恢复权限变化、断流 Range/If-Range 继续和会话撤销均已验证，原始成功/环境失败及详细限制见 [报告](MACOS-PERMISSION-NETWORK.md)。620e4b1 精确 CI 已全通过，新批次单独核对。

同一最新产品代码再次运行 opt-in 四进程 GiB 场景通过（包 249.240s），原报告 MACOS-LARGE-FILE-620E4B1-20261121.json 的 App/Core 指纹匹配 620e4b1 和当前产品文件。半程确认 541,065,216 字节、原 ETag/If-Range 恢复、未确认后缀截断、最终 1,073,741,997 字节全摘要与 <512 MiB 门槛均通过，最高阶段结束时进程高水位 82.625 MiB；方法/测量点见 [大文件记录](MACOS-LARGE-FILES.md)。

## 原生旧预览兼容专项

`swift test --package-path cloudnest_macos --filter LegacyPreviewTests` 验证五种旧状态原始 journal/文件保留、不发送旧下载请求、相邻正常下载继续取消、路径组件/别名/未知符号链接，以及普通/历史版本新任务拒绝旧区域。初始 9 条失败和 scoped 书签遗漏的 3 条失败均保留。最终普通 Swift 42 项注册，实际 30 项/12 条件跳过（0.094s）；真实默认 10 项加受限 1 项通过（9 项跳过），Go 包 70.424s。最终独立应用在全新夹具验证 5 个历史 journal 和 11 个数据文件全部字节不变、新版 Quick Look 真实正文/回收与历史共存；应用、服务正常退出。协议、失败与最终源码指纹 JSON 见 [旧预览兼容](MACOS-LEGACY-PREVIEWS.md)。c6db8b9 基线 CI 已全通过，新批次单独核对。

## 原生操作身份专项

此批 a50e762 的双平台原生 CI 44872184196 与完整后端 CI 44872184221 已全通过，精确结果另记 G08。

`swift test --package-path cloudnest_macos --filter TransferIntentTests` 运行可控响应/队列回归，覆盖旧选择、迟到 200/401、同账户新登录与关闭旧工作任务。新双账户联调由 `python3 scripts/test-macos-backend.py` 的默认真实 suite 执行；可用 `CLOUDNEST_SWIFT_TEST_FILTER=realBackendTransferIntentStaysWithItsAccount` 定向运行，仍需独立本机 MySQL/Redis 依赖。受限账户按条件跳过该写用例，不把跳过计为执行通过。详见 [身份协议与本批结果](MACOS-OPERATION-IDENTITY.md)。

## 原生连续下载与 opt-in GiB 验收

同提交 168b026 另完成两目录实际批量移动、另一客户端先回收一项后的批量部分失败/重试/回收站 GUI，真实认证 API 回读 ID/父目录/回收结果一致。应用与私有后端均正常退出，范围及原始 JSON 见 [G08 批量验收](G08-MACOS-FILES.md)。这是过期选择场景，不替代权限撤销或中断移动。

同提交的产品 App/Core 另以临时测试入口 defaultSize=640×440 构建，系统实际整窗为 640×492 点（2× 截图 1280×984），已核对 Table/检查器/侧栏/版本 sheet/搜索与原生工具栏溢出。临时入口仅改变初始尺寸、未改产品视图；默认文本大小/浅色的单显示器结果不替代文字缩放。来源指纹、观察与局限见 [尺寸记录](MACOS-NARROW-GUI-20261121.json)，应用及服务均正常退出。

168b026 精确原生 CI 44897677900 与后端 CI 44897677945 全通过。双平台各 27 项基础/Keychain、10 项默认真实后端加 1 项受限会话，以及非 UTC 时间、Universal Release/签名/双架构和 UI 入口；后端普通 394.079s、网络 97.509s、AI 44.528s 及 Agent/HEIF/漏洞全通过。详细平台/用例耗时见 G08，doc-only 后续提交不冒用此 SHA 的 run。

`python3 scripts/test-macos-backend.py --large-file --report /tmp/new-native-large-file.json` 运行四个独立 Swift 进程的真实 GiB 恢复验收；需要 macOS、本机隔离 MySQL/Redis 与至少 8 GiB 临时空闲卷，报告独占创建。不能和 --filter/手动 UI 夹具组合，普通 CI 不隐式跑 GiB。定向请求计数可用 `CLOUDNEST_SWIFT_TEST_FILTER=realBackendStreamingDownloadRequestBudget python3 scripts/test-macos-backend.py`。GUI 使用既有 `CLOUDNEST_NATIVE_UI_FIXTURE_DIR` 与额外 `CLOUDNEST_NATIVE_UI_LARGE_FILE=1`，只给私有夹具设置 10240 KiB/s，不增加产品选项。

2026-11-21：普通 Swift 38 项注册、26 项实际通过/12 条件跳过（0.081s）；完整默认 10 项真实联调和受限 1 项通过（其余 9 项跳过），包 74.745s；最后严格计数版本又通过 24.006s。四进程 1 GiB + 173 字节验收包 242.338s，通过上传/下载暂停退出恢复、后缀截断、强 ETag/Range 与完整摘要，每进程真实峰值 <512 MiB（最高 160.58）。另三进程实际 GUI 正常 Quit/重开恢复通过，结果 SHA/字节一致、无 part，采样峰值最高 212.63 MiB。首轮观察器错误导致失败，原始报告保留；修正观察器 defer 后同门槛完整重跑。具体日志路径、原始成功/失败/GUI JSON 与环境/吞吐率边界见 [大文件验收](MACOS-LARGE-FILES.md)。

## 2026-11-21 G09 原生 AI 首批

普通 Swift 注册 47 项，33 项实际通过、14 项条件跳过（0.084s）；最终完整真实服务 Go 包 74.722s，默认 11 项/受限 2 项实际通过，真实模型场景另行 opt-in 执行。实际 Ollama embedding、Go 持久索引、Swift TLS 检索/原文/跨用户隔离及搜索结果全文下载通过，Go 场景 8.78s/Swift 0.632s。两轮实际 GUI 的指纹、入队/当前索引、下载摘要和初始深浅色/640 点宽布局分别留档；最终 Universal Release/双架构/签名通过。编译错误、过宽夹具查询及真实 202 误报的首轮失败也记录于 [G09](G09-MACOS-EXTENSIONS.md)。新提交远端 CI 发布后按精确 SHA 单独核对；不把本批当成全 G09 验收。

G09 后续 FRP 读取批次：普通 Swift 注册 49、实际 34 通过/15 跳过（0.090s）；最终串行真实 Go 包 77.449s，原默认 11/受限 2 项，加 FRP 所有者/受限各 1 项通过。四详情页最终 GUI/五张 API 回执、首轮端口显示问题与修复、模型并发资源失败分别留档；最终 Universal Release/双架构/签名通过，见 [FRP](MACOS-FRP.md)。新提交 CI 发布后按 SHA 另核对；未将只读元数据当成实际隧道。

## 2026-11-21 G09 原生 FRP 命令与视觉复测

普通 Swift 注册 58 项，实际 42 项通过、16 项条件跳过（0.119s）。五项存储和三项 manager 用例覆盖先落盘后 HTTP、原键重开、互斥/取消/关闭、旧身份、坏记录/链接保留、路径替换和容量限制；定向真实 FRP 所有者/受限各两项通过（Go 包 8.913s）。最终完整 Swift/Go/MySQL/Redis 串行回归通过（Go 包 77.550s），默认 11 项实际通过/3 项条件跳过、受限 2/12；FRP 所有者及受限账户另各两项实际通过，同时执行 HTTP 断流回归。真实事务成功后截断回执，再开 manager 用原键恢复同命令，不新增队列记录。首轮组合测试的读取断言错误假设仅有一条命令，已改为核对既有夹具 ID，保留失败日志。

实际原生 GUI 使用官方 frpc/frps 0.71.1 和生产 Agent，部署/诊断/停止/启动/重载五条 succeeded、各 attempts=1，真实三隧道到达上游、停止关闭 TCP；预制未确认检查点重开后点击原请求重试，全体服务器回执与完成时间不变。首轮关闭按钮被长内容挤出的问题与最终修复分别保留 passed=false/true；应用正常退出，Agent/frps 无强杀停止，测试后端退出及全部端口关闭。证据、源码/二进制指纹与范围见[命令验收](MACOS-FRP-COMMANDS.md)。该检查点注入不是实际崩溃，真实丢回执单独由上述 HTTP 故障测试覆盖。

最终正式 Universal Release 构建成功，arm64/x86_64 和严格签名验证通过。恢复的 `qwen3-vl:2b` 真图片/EXIF/OCR/语义与跨用户隔离测试通过（46.18s，包 48.104s），仍保留 4B 并行及串行失败与 8 GiB 资源门槛，见 [2B 原始观测](MACOS-AI-VISION-2B-20261121.json)。本批不是整个 G09 或 G10 验收；精确提交 CI 发布后单独核对。

G09 服务器原生管理：普通 Swift 注册 60 项、43 项实际通过/17 项跳过（0.123s），最终完整真实服务通过（Go 包 76.824s），默认 11/受限 2，加 FRP 所有者/受限各 3 项实际通过。新增真实服务器创建、保留/清除/替换、版本冲突不覆盖、游标与空页；客户端分页取消/旧身份/坏游标拒绝通过。实际 GUI 确认、六张 API 回执、第二客户端推进后的原生 409、参数拒绝纠错、浅/深色及 640 点宽均有指纹报告。正式 Universal Release/双架构/签名通过。首轮独立 UI 编译因构建期间输入文件变化被拒绝，固定源码后重新构建通过，失败不计验收；见 [服务器说明](MACOS-FRP-SERVERS.md)。新提交 CI 另核对，未声称最小高度或完整 VoiceOver 通过。

2026-11-22 G09 配置流程：普通 Swift 注册 63、实际 45 通过/18 条件跳过（0.121s）；最终完整真实服务 Go 包 78.521s，默认 11/受限 2，FRP 所有者/受限各 4 项实际通过。新增非脱敏拒绝、预览取消/未见内容不可保存、保存去重、历史保留、旧服务器版本拒绝，以及配置追加不入队部署命令。最终 GUI 实际生成配置 2、独立部署/三隧道，从历史 1 追加配置 3 后确认仍运行 2，再部署 3 并取得新 config_id=3/三 registered 采样、三上游响应及停止后新 stopped 采样。三条命令 succeeded/attempts=1，正常关闭及无强杀清理，Go 夹具 320.407s；首轮 continuation 间隔导致二十分钟夹具 expired/exit 1 单独保留。最终 Universal Release/双架构/签名通过，见 [配置证据](MACOS-FRP-CONFIGS.md)。精确新提交 CI 另核对。

2026-11-22 G09 设备管理：普通 Swift 注册 65、实际 46 通过/19 跳过（0.115s），最终完整真实服务 Go 包 84.489s（默认 11/受限 2，加 FRP 所有者/受限各 5 项实际通过）。七项设备 race 全通过（6.074s），覆盖本批原子内容比较/显式清空/旧请求兼容及既有保留、审计失败、锁后归属、字段/筛选、Schema 升级和漂移、退役与创建映射并发。GUI 实际新增、第二客户端推进后旧窗口冲突不覆盖、清空/停用、两设备退役与保留元数据、浅/深色和 640 点宽均有源码/后端/二进制指纹；私有后端正常退出 439.747s。Universal Release/双架构/签名通过，见 [设备证据](MACOS-FRP-DEVICES.md)。新提交 CI 发布后单独核对。

2026-11-22 G09 映射管理：普通 Swift 注册 66、实际 47 通过/19 跳过（0.125s，本轮启用随机服务名 Keychain 测试）；完整 TLS/Go/MySQL/Redis 联调 80.404s，默认 11/受限 2、FRP 所有者/受限各 6 项实际通过。新增映射生命周期测试包括旧全局 HTTP 正端口兼容、TCP 自动分配/禁用/编辑、设备绑定拒绝、过期基线 409、HTTP/S 规范化及转回 TCP、删除后配置保留且无隐式命令。九项映射 race 全通过（6.447s），包括本次两个并发写入只一项成功/一条审计及既有范围/唯一约束/锁后归属/审计原子性/Schema 漂移。最终原生 GUI 创建三协议映射、第二客户端推进后旧表单冲突、独立配置预览/保存/部署、删除映射资料保留三条实际隧道、独立停止与新心跳 config_id=2 全通过。应用正常退出，私有服务无强杀退出（507.830s）、七个端口全关；首轮 expired/exit 1 及失败报告保留。Go check/test、服务端/Agent macOS/Linux 双架构构建、Universal Release/严格签名及 diff 检查通过，见 [映射协议及原始报告](MACOS-FRP-MAPPINGS.md)。精确提交远端 CI 另核对，其余 G09–G11 继续。

2026-11-22 G09 注册/撤销：普通 Swift 注册 70，50 实际通过/20 跳过（启用 Keychain，0.128s）；新增密码错误/失效 JWT、错误设备回执、空 204、关闭/换账户迟到码及过期状态清除测试。最终完整 TLS/Go/MySQL/Redis 联调 73.955s，默认 11/受限 2、FRP 所有者/受限各 7 实际通过。真实申请替换/一次兑换/旧凭据保留至兑换/轮换/双撤销、401 保留有效会话与真正失效清除均通过。GUI 真实错误密码后纠正、两次遮罩发码/一次显式复制、实际 Agent CLI 从私有交接 stdin 兑换并在线、第二码不打断既有心跳、原生撤销后 Agent 自行 HTTP 401 退出/待兑换码拒绝、重新打开空表单且安全框粘贴为空、深浅色与正常退出均有指纹报告。Go 夹具正常退出 370.202s，无强杀、七端口关闭；真实 Agent 预期退出码 1，所属验证控制器成功码 0。未在此设备部署隧道，不冒充停止/释放验收。完整 Release/双架构/严格签名通过，见 [注册证据](MACOS-FRP-ENROLLMENT.md)。此前映射提交 d8cb382 的原生 CI 45090903614 与后端 45090903664 全通过；双平台实际映射用例与后端并发内容基线测试均在日志确认，完整后端 497.218s、网络 98.319s、AI 61.023s 全通过。新提交 CI 另核对。

2026-11-22 G09 协作空间：普通 Swift 73 注册、52 实际通过/21 跳过（Keychain，0.127s）；完整真实 TLS/Go/MySQL/Redis 81.381s，新增 Workspace 所有者/受限各 1 项实际通过（原默认 11/受限 2、FRP 各 7 不变）。四项 Workspace race 4.695s，覆盖条件改派/删除/只新增、旧调用、并发一成功/一审计、管理员边界、文件角色及旧根迁移。原生创建空间/查看者并复制个人文件；独立成员专项旧 viewer→另一客户端 editor→原生 admin 拒绝，刷新后原生 admin 成功，再原生移除后实际 403/文件保留；最后文件专项表头/角色副标题完整、查看者 NSSavePanel 78 字节下载、另一客户端授 editor 后原生刷新/OpenPanel 上传 46 字节及实际归属/正文回读、另一客户端撤销后原生清除共享页面均通过。前两轮行高/顶部裁剪和四小时续接夹具过期未冒充通过，两个正常专项后端退出 309.637s/731.440s，均无残留监听。浅色及深色缩窄截图有证据，未确认 640 点最小宽或完整 VoiceOver。Universal Release/双架构/严格签名、Go check/test/macOS/Linux 双架构构建及卫生通过。首轮普通取消用例暴露终止竞争，取消错误断言未放宽，修复后 32 轮及最终回归通过。细节见 [空间协议与原始报告](MACOS-WORKSPACES.md)。前一注册提交 9bd004a 精确原生 CI 45092734351、后端 45092734352 全通过；新提交 CI 另核对。

2026-11-22 G09 单文件协作者：普通 Swift 77 注册/55 实际/22 跳过（Keychain，0.127s）；完整真实 TLS/Go/MySQL/Redis 81.987s，新增所有者/受限账户各 1 项协作用例实际执行。只读下载验证正文、写入 403、升级后重命名、禁止再授权、旧更新/撤销 409、错误文件绑定拒绝及撤销后下载失败/所有者保留均通过。两项 Go race 2.603s 包括历史重复授权和并发只一成功/一审计。双账户 GUI 实际添加只读、另一客户端升级后旧原生表单拒绝、刷新后原生降级、只读者无管理控件、原生撤销后对方姓名/文件/选择清理通过，正常关闭两应用及 244.038s 私有夹具；报告见 [授权说明](MACOS-FILE-COLLABORATORS.md)。Universal Release/双架构/严格签名通过。前一空间提交原生 CI 45123676650 两平台实际 Workspace/取消测试均通过，后端 45123676654 首次 AI 扫描 PDF 断言失败保留，本机原生 PDF race 3.299s、完整 AI 协议 race 27.455s 通过，原 SHA Linux 重试待核对。

2026-11-24 G09 分享管理：普通 Swift 81 注册/58 实际/23 跳过（Keychain，0.138s），完整真实 TLS/Go/MySQL/Redis 89.420s，新增分享所有者/受限账户各 1 实际执行。七项 Go 分享 race 10.757s，含当前授权文件名、并发额度、保护/审计脱敏/迁移/ZIP/跨链接限流和撤权失效。实际原生创建一小时/提取码/单次、原生计数刷新和耗尽、第二种无到期/无限/无提取码、侧栏两记录及分别确认撤销通过；独立匿名请求校验 78 字节与第二次 410，第二被捕获链接撤销后 404，原文件保留；不冒充接收分享的原生流式下载或跨应用粘贴。最终 GUI 源码指纹一致、浅深色通过，应用/服务正常退出 229.545s、端口关闭；隔日中断首轮与初始环境启动失败分别保留。Universal Release/双架构/签名、官方同版本 Go 工具链恢复后模块校验及 check/test/双平台四架构构建通过。既有缩略图 TCP 测试同步修正后真实 race 三次通过（包 5.427/4.214/4.197s），锁/取消/零计费断言未放宽；首次一 KiB/s 等响应超时保留。原 9948d10 双平台原生 CI 实际协作用例通过，后端缩略图测试失败及更早 PDF 状态失败均保留，详见 [分享与 CI 记录](MACOS-SHARES.md)。

2026-11-24 G09 原生分享接收：启用隔离 Keychain 普通 Swift 90 注册/66 实际/24 环境跳过，0.125s；新公开接收默认真实 race 136.057s，实际文件 16 MiB+173、空文件、根目录加子文件 ZIP、错误提取码/过期/单次额度/重定向/无账户头/故意正文损坏均通过。取消在 16 KiB、1.611s 结束服务响应且父上下文取消/读租约释放；6 次实际下载无自动重放。原观察器正常返回路径漏掉 http.ErrAbortHandler，defer 修正后观察到真实取消；未修改产品 DownloadStream。静态替换 .part 路径先复现错误发布，新增 inode/设备绑定后拒绝。Universal Release/双架构/严格签名通过。独立 GUI：API 准备受保护分享，原生列表复制→退出登录→登录页粘贴→提取码/来源确认→系统保存面板→确认→78 字节完整摘要；无 Authorization/Cookie、次数 1、无 .part；关闭重开清空，浅/深色及正常退出观察通过，后端 200.34s/端口关闭。计数为读取时快照，未宣称下载后自动刷新；最小尺寸/VoiceOver/聚合资源仍开放。原始报告与边界见 [接收端记录](MACOS-PUBLIC-SHARES.md)。

2026-11-24 精确 ea4c42d CI 后续：原生 45415678486 两任务与后端 45415678562 五任务全部成功；主任务完整回归 337.158s、网络 97.241s、AI 35.728s。日志确认实际新分享与原缩略图 TCP 2.45s 通过；扫描 PDF 故障用例在同 Linux Poppler 版本通过 0.63s，原失败记录和根因未确认状态保留。

2026-11-25（UTC）G09 设置：普通 Swift 97 注册/72 实际/25 环境跳过，隔离 Keychain，0.131s；六项新增协议/状态测试覆盖 scope、未知/重复行、null 编码、旧能力只读、本人键集合、403 清空/旧身份与未知写入防重放。初版 URLProtocol 的 httpBody 空值崩溃、未真正注销及夹具 logout 回执缺字段三次失败均保留，未冒充产品修复。设置专项真实 race 23.959s，包含三个 Swift 角色、两项新条件写入/隐私并发、原设置审计回滚及速率协议。最终完整原生 TLS/Go/MySQL/Redis race 140.016s，实际新增设置三账户各 1 项，所有既有会话/FRP/协作/分享/匿名接收继续通过。Universal Release/双架构/签名、Go vet/build/单元 race 与 macOS/Linux 两架构服务/Agent 构建通过。GUI：管理员原生 24→48、独立客户端 72 后旧原生 96 冲突不覆盖、刷新后原生 96；个人 23:00–06:00、第二客户端 21:00 后旧 22:00 拒绝、刷新后原生关闭；普通账户没有系统编辑按钮，只保存本人 08:00–09:00，两人配置及全局均按预期。浅深色/底部滚动已观察；应用正常退出、服务退出 244.358s、API 端口关闭。指纹、独立准备和实际动作见 [设置报告](MACOS-SETTINGS-GUI-20261125.json)。最小宽/VoiceOver、持久写入恢复和完整异常矩阵未宣称通过。

分享接收精确提交 eb5019e：原生 CI 45424604210 两平台和后端 45424604397 五任务全部成功，日志确认真实接收测试执行、取消在 16 KiB 和约 1.189/1.156s 结束。两平台完整联调 114.548/147.905s；后端主回归 479.988s、网络 97.828s、AI 58.288s，缩略图 TCP 3.11s、原扫描 PDF 故障用例 1.06s 通过，原失败根因未确认状态保留。

2026-11-27（UTC）原生夹具 peer 预算：原设置 95b8554 的后端五项任务全通过（主 317.626s/网络 97.120s/AI 34.117s），Xcode 27 原生全通过；macOS 26 job 139005143424 在 2026-11-25 05:45:32 UTC 最后受限 Workspace 登录 429，随后身份 nil，原始失败保留。同一物理回环 peer 最后一分钟有 31 次跨套件尝试。测试 TLS 服务器仅对确认的回环连接赋予既有夹具独立 peer，真实 TLS/IO/取消仍在；不改生产阈值/窗口、不清计数、不自动重试 429。新增两夹具真实 TLS 预算场景：两次 seed 后 28 成功，第 31 次 429/Retry-After，其他夹具成功而原夹具仍拒绝；转发头不绕过。原两实例并发/故障/窗口恢复三项保留，定向 race 包 5.099s。最终完整原生 race 143.183s，包含此前失败场景、设置三角色及所有会话/FRP/协作/分享/匿名接收，新取消响应 16 KiB/1.613s 且父上下文取消。App/Core 与生产 middleware 无变更，原 GUI/Release 源指纹保持；精确新 CI 另核对。证据见 [隔离验证](NATIVE-FIXTURE-PEER-BUDGET-20261127.json)。

2026-11-27（UTC）审计最终验证：完整原生 TLS/Go/MySQL/Redis race 回归通过 145.485s，包含新审计三角色（7.36s）及原会话/文件/FRP/Workspace/协作/分享/接收/设置与 peer 限额回归。审计慢响应在 16384 字节取消、父上下文取消，临时容量归零；原匿名接收亦在 16384 字节/1.805s 停止。普通 Swift 104 注册/78 实际/26 跳过（Keychain，0.125s），专项审计/游标/CSV race 15.277s；相关 Go 单元 race、go vet、Darwin/Linux × arm64/amd64 的服务与 Agent 八个构建、Universal Release/双架构/严格签名和仓库检查均通过。65 App/Core 文件在真实双账户 GUI 前后指纹不变，服务正常退出 200.113s、TLS 端口关闭，见 [审计说明](MACOS-AUDIT.md) 和原始 GUI JSON。源码/日志哈希见 MACOS-AUDIT-VALIDATION-20261127.json；本地成功不替代发布后精确 CI。最小窗口/说明截断/完整辅助功能和 G10/G11 等剩余范围不变。

2026-11-27（UTC）照片/Live Photo最终验证：普通Swift113注册/86实际/27跳过（独立Keychain，0.161s），完整TLS/Go/MySQL/Redis原生race161.352s；新增六场景含所有者、206响应途中关闭、图片单源读取、双源读者、撤权、受限路径。实际部分响应256字节后父上下文取消、读取租约释放，客户端三秒内关闭并清理。所有新预览为固定版本路径，无latest；实际下载JPEG/MOV再交PHLivePhoto完整加载。媒体/旧类型/原绑定迁移专项第二轮25.127s（原生16.38s），补取消初次专项18.625s，最终更强断言以完整回归为准。Go make check test、Darwin/Linux×arm64/amd64服务/Agent八个构建、Universal Release/严格签名/仓库卫生通过。初轮GUI裁剪失败保留；后续仅App两文件布局/身份重建修改，Core/Go不变，Release复建和最终两账户GUI通过，服务356.537s/端口关闭。72 App/Core指纹一致，实际PNG2254字节、JPEG3587/MOV5634字节与摘要核对，系统播放开始/结束和移动画面均观察。API准备/授权及原生动作分开，API为读取者阶段重建pair2不冒充原生重建。见 [协议](MACOS-PHOTOS.md)、两轮GUI原始JSON及MACOS-PHOTOS-VALIDATION-20261127.json。审计fdff5b1精确双平台原生/完整后端CI全通过；新照片CI发布后核对。

## 2026-11-28：独立自然照片、模型包装与视觉失败诊断

- 首轮旧qwen3-vl:2b自然照片用例FAIL165.44s/包168.037s：第一图retry/model_unavailable，没有索引或查询结果。独立生产provider捕获HTTP200、done_reason=length、content空且推理重复至4096token；报告只保存安全摘要及私有原响应hash。没有把它断言为OOM、网络不可达或解释旧4B全部失败。
- 新诊断回归首轮四子项三失败（34.74s/包36.812s），整改后同四项PASS32.98s/包34.700s，验证新固定码、终止/有限重试、公开API无原文、零部分结果和租约释放。aiindex/retrievaleval单元PASS，Go make check test及八目标构建PASS。初次AI专项45个顶层通过、1个顶层与4个PDF子项缺少Poppler而跳过（81.017s），不计作完整PDF验证；原生补验另列。
- 用户授权新增官方qwen3-vl:2b-instruct，digest afc393e3572c07db0bc84aa460d928a16c75f3fbb9ca9e0dccc4fbd2dafb573e、1930568531字节，旧模型全部保留。固定六来源/七上传/16查询真实评估PASS318.25s/包321.000s；dev/heldout各R@5=1、MRR=1、负例2/2为空，全部首项相关，七项权限/日期/重建/503边界通过。仍有七条尾部误匹配，14/21返回项相关，不以门槛通过宣布通用精度完成。原始报告与固定标签/许可/哈希见[自然照片报告](AI-NATURAL-PHOTOS.md)。
- 同新包两组合成图像的真实OCR/EXIF/语义/跨用户/回收回归PASS30.31s/包33.525s，保留Laptop、5999、文档保留IP。旧包此前同用例55.88s/包58.642s通过仍不能证明自然语料。未改提示词、生成/上下文上限或0.4/0.25阈值。
- 普通Swift启用Keychain，113注册/86实际/27条件跳过，0.342s。新诊断说明的Universal Release、x86_64/arm64和严格签名PASS，不冒称新GUI操作。329个指定Go/App/Core/评估文件在真实模型运行前后指纹一致；新PDF测试作为后续独立验证，不改写前批测试覆盖。新CI发布后按精确SHA和实际新增用例核对。

Native Poppler follow-up (2026-11-28 UTC): private official 26.11.0 bottles and dependencies were hash-verified, relocated only inside the task runtime, and checked using pdfinfo/pdftotext/pdftoppm. The final AI suite passed all 47 top-level cases, zero skips, 65.399s. The added real scanned-PDF output-limit case passed in 0.53s and verified no partial index, stable public diagnostic and released source lease. This supersedes the local coverage gap above, not the retained historical Linux PDF root-cause investigation. Exact source, package and log hashes: [validation](AI-NATURAL-PHOTOS-VALIDATION-20261128.json).

2026-11-28 UTC model selection: explicit 4B Instruct failed the first image (128.31s, package130.295s); bounded provider logs and the actual 70-sample failure window are retained, without claiming proven OOM. Explicit 2B Instruct passed unchanged v1 (30 files/24 queries,74.743s) and stress-v2 (48/24,71.782s), six permission/calendar/outage boundaries each, and six empty negative queries each. Final PDF/manual OCR passed41.598s after correcting the test's hardcoded model-name assertion; the initial test-only failure remains recorded. No labels, content assertions, quality gates, thresholds or production inference budgets were relaxed.

After changing only the new-install visual model fallback, the three real-model cases ran without a model override variable and passed58.476s; Go check/unit race and opt-in evaluation compile passed; all47 AI integration cases passed64.036s with zero skips. Existing explicit settings, generation default and historical models remain untouched. Read-only private resource sampler was exercised, including exclusive0600 output and overwrite refusal. Matrix/source/log hashes and limitations: [model selection](AI-MODEL-SELECTION.md), [default validation](AI-MODEL-DEFAULT-VALIDATION-20261128.json). 020a47b's exact native/backend CI is all green; this next batch's checks are verified after publication.

36cd4d4 exact CI is all green, actual native/backend logs verified: macOS26 full148.542s/nonUTC13.486s/photos16.85s; Xcode27 full215.230s/nonUTC10.188s/photos55.91s; both fixed-version4/3/1, Universal Release/strict signing/UI harness complete. Backend full448.610s/network97.896s/AI89.401s, four visual diagnostics37.62s/PDF output limit0.93s; historical scanned-PDF case passed0.91s without establishing its first failure cause. [CI record](AI-MODEL-CI-20261128.json).

Generation/summary follow-up: seven unsafe-provider protocol cases and all three actual SQL/source/grant/recycle races failed before changes. Shared bounded provider and atomic summary publication now reject those states without partial metadata/history or provider text. Go check/full unit race passed; final50 AI cases passed68.174s, zero skips; full native11 top-level cases passed164.026s, zero skips, photos14.58s/fixed-version4/3/1. Prior cancellation fake-server shutdown failure62.841s/stack, test compile failure and old Office preflight failure66.475s are retained with repairs described, not hidden.

Actual old4B summary failed120.65s/package121.841s (HTTP502 at2m; assistant unexecuted). With unchanged555 source fingerprints, explicit2B Instruct summary/assistant passed5.48s/package8.527s, checking backup/restore facts, guide code, digest/source SHA/history/lease. Only then was the new-install generation default changed; no model override rerun passed4.98s/package7.914s. Existing settings/models retained. 180 two-second read-only samples preserve a roughly10s startup gap caused by an initial sampler CLI usage error. Two later aisearch-only legacy model fixtures were pinned explicitly and covered by final50, not attributed to the earlier compiled model/native suites. [Implementation](AI-GENERATION.md), [model records](AI-GENERATION-MODELS-20261128.json), [final validation](AI-GENERATION-VALIDATION-20261128.json). New exact commit CI is checked after publication; long-document quality and full G10/G11 remain open.

2026-11-29 UTC: dce05f2's native/backend CI all green; actual logs verified macOS26 full168.196s/nonUTC12.260s/photos28.93s, Xcode27 full237.589s/nonUTC12.037s/photos66.83s; backend full494.248s/network97.862s/filteredAI101.908s. Audit found the old AI family selector omitted Summary/Generation integration. This G10 batch changes it to all ^TestAI under aisearch, keeping the3m watchdog; remote inclusion must be verified on the new commit, not attributed to those old green runs.

Actual pre-root workspace6e2c879/current dce05f2 upgrade and offline recovery passed18.91s/package21.834s on private MySQL8.4.13. Old TLS creates real users/workspace/member/uploads/versions/grant; explicit legacy file tags are SQL-only fixture setup. Four old/new/recovered/re-upgraded server phases preserve owner versions1/2 and granted reader version1, denying ungranted member. Corrupt SQL refused before execution; staged physical copy, checked business records and complete specified schema metadata fingerprints match. Actual new startup refuses the earlier version-upload-binding migration gate, without changing schema. First unused import, missing mysqldump and over-specific root-error assertions remain recorded. Private official client bottle version8.4.13.1 was hash-verified/relocated, actual client8.4.13. No production DB, environment or service changed. [Scope/repro](WORKSPACE-UPGRADE-RECOVERY.md), [raw run](WORKSPACE-UPGRADE-RECOVERY-20261129.json), [sources/logs/runtime ledger](WORKSPACE-UPGRADE-VALIDATION-20261129.json). New Linux8.0 job is pending exact-SHA CI; this does not complete all G10/G11 or incident credential recovery.


2026-11-30 model migration execution: production Go source a36a325 (later documentation only) passed 21 actual MySQL cases in 21.05s/package23.741s, including process SIGKILL, DDL/checkpoint gap, transactional FRP history rollback, two frozen legacy catalogs, independent FK/ledger recovery, rejected plans/journals, production CLI, restricted reader and actual upload/download bytes. All595 source/runtime/catalog fingerprints matched before/after. Go check/full unit race/tagged vet, repository and shell checks passed. Earlier reference-fixture six-case10.017s and catalog export0.32s/replay1.60s have separately recorded source scope. Same-source actual workspace four-phase recovery passed22.79s/package24.518s; pre-ledger FRP50ac977 upgrade passed12.56s/package14.300s. Both used the same new binary hash. The original cbad initializer export is explicitly distinguished from actual recent-binary rehearsals. First fixture failures are retained. New commit CI remains pending; fc4f3eb previous CI is all green with50 AI tests/zero skips, without proving the new commit. [Protocol](MODEL-MIGRATIONS.md), [machine ledger](MODEL-MIGRATIONS-VALIDATION-20261130.json).


2026-11-30 collation follow-up: cb37ac6 main integration FAILED508.240s with nine real CLI/startup failures at file.filename; subsequent network/AI/final checks were skipped. The other six backend jobs and both native platforms completed successfully; exact job records are in [the new ledger](MODEL-MIGRATION-COLLATION-20261130.json). A two-existing-test order reproduced4.701s/package failure; two new focused regressions failed before the fix. Canonicalization removes only redundant column charset/collation equal to the table defaults; precisely known binary filename adoption retains comparison and fingerprints the actual definition. Final23 migration cases passed26.32s/package28.089s,12 affected/privilege cases48.302s. Actual original initializer/current CLI13.86s/package15.592s, old FRP13.03s/package15.783s, workspace recovery23.12s/package24.838s all passed on production source6a11395; all three new binaries have identical hash.596 fingerprints were stable for each recorded suite; the core23 run preceded only a private-runner test-account grant change. First original fixture GET/admin404 and private Mac operator missing PROCESS failures are preserved with their repairs. New commit CI remains pending.


2026-12-03（UTC）：[普通文件列表分页](FILE-LISTING-PAGES.md)已接入服务端全目录筛选/排序与原生增量加载，真实127个API目录TLS/Core联调和全量387项后端回归通过（528.786s），619项源码/运行时指纹相同。普通Swift118注册/89实际/29跳过、双架构Release/严格签名/harness和归档七类拒绝通过。GUI因cgWindowNotFound且用户目前不能保持桌面可见而待补，独立夹具已停止；新CI单独核对。搜索OFFSET/规模、其他G10及全部G11继续，延后Review未读、PR未合并。


2026-12-03 分页CI补记：43db2f9后端十项/Xcode27通过，但Xcode26.6两个架构的FileBrowserView.swift:103表达式类型检查超时，PR/push两次一致，后续harness/打包跳过；真实Core联调通过不替代Release。已拆分Table/分页栏/预览/错误视图表达式，保留原绑定与操作，精确新CI独立验收。见[失败票据](FILE-LISTING-PAGES-CI-20261203.json)；GUI按用户要求待桌面可用，继续不依赖屏幕的工作。


2026-12-03（UTC）：[SQL错误日志](SQL-LOG-PRIVACY.md)已实际复现参数化仍通过驱动Message回显绑定值，改为固定JSON保留代码/耗时/行数；Go全单元race/vet/build/模块校验及388项完整回归通过（511.024s），622项指纹一致。d34bfa5的12项PR CI含Xcode26/27 Release/归档均通过，但同head push遥测测试把网络进度误当持久检查点而失败，原失败保留；[独立关口与明确持久等待](NATIVE-TELEMETRY-CHECKPOINT.md)修复后3轮专项及完整11项原生联调通过（158.866s），产品源码未因该测试修复改变。新CI独立核对；GUI按用户要求待桌面可用，G10/G11继续，延后Review未读、PR未合并。


2026-12-03（UTC）：新增[管理员运行指标与只读监控告警](RUNTIME-METRICS.md)：固定规模HTTP计数/耗时桶、Go运行时和SQL/Redis池统计，RequireAdmin与认证前500ms预算；真实授权/撤权/隐私/SQL池等待用例通过。实际监控命令在一次性TLS服务上验证依赖故障与池压力的连续告警/恢复、不可信TLS/重定向拒绝及真实堆阈值。Go并发/panic/流中止、Python文件/协议与发布保护通过；完整回归/网络/实际发布与新CI独立核对，不以旧head成功代替。本批不操作生产库/服务，GUI按用户要求延后，整个G10/G11继续。


运行指标本批最终本地验证：全Go单元race/vet/build/tagged-vet、392项完整integration（522.601s、三项opt-in跳过）、两项慢下载网络（102.854s）通过。626项Go/Swift/运行时选集和另5项Python/工作流输入前后相同；实际本机原生服务器/Agent发布包及包内监控摘要/帮助命令通过。日志/源码范围见[RUNTIME-METRICS机器账本](RUNTIME-METRICS-20261203.json)，新CI按实际提交核对。


### 历史时间执行与离线恢复

普通 integration 包含 `^TestMySQLTimeExecution` 的真实 CLI、事务审计、混合时区、NULL/微秒、并发及 SIGKILL 两种边界测试。子进程执行同一 store 事务；观察钩子只在真实 SQL 完成后阻塞，不替换数据库或业务函数。默认不运行模型/公网 FRPS/GUI。

SQL 恢复专项必须独占全新空数据库，不能与其他夹具放在一次运行中。Docker（标记为测试的容器）使用：

```sh
./scripts/test-integration.sh -tags=integration,legacyupgrade,timeexecutionrestore -run '^TestMySQLTimeExecutionBackupRestore$' -timeout=3m
```

macOS 使用现有私有 MySQL/Redis 路径变量，再提供 `CLOUDNEST_TEST_MYSQL_CLIENT_PREFIX`（其中 bin/mysql、bin/mysqldump），运行：

```sh
python3 scripts/test-macos-backend.py --go-tags integration,legacyupgrade,timeexecutionrestore --filter '^TestMySQLTimeExecutionBackupRestore$'
```

专项先检查 `disposableConfig` 且数据库无表，再创建夹具；实际备份为私有目录 0600 文件，恢复前核对摘要。只恢复本次新建库的两份 SQL 快照，物理文件/Redis保留；不把它当成完整生产灾后凭据恢复。此专项已接入 Linux 模型结构 CI 的独立临时容器步骤。


### 文件搜索和原生媒体游标

`python3 scripts/test-macos-backend.py --filter '^TestSearch|^TestMediaSearch|^TestMacOSClientSearchPages$'` 使用新的私有 MySQL/Redis，执行真实 TLS 10001 行完整游标遍历/EXPLAIN、当前授权与锚点变化、认证池等待期限，以及独立 Swift Core 的127张JPEG/55个动态候选分页。动态候选是模拟MOV字节，不据此声明播放。Go上传/当前权限/真实缩略图由实际后端完成，URLProtocol只用于畸形契约/降级/有界历史状态测试。

默认原生脚本已将 `TestMacOSClientSearchPages` 加入原有11项验收，因此两平台原生CI也会执行。普通Go全量仍为 `--filter '^Test'`；GUI明确保留待测，不以harness编译代替。旧分页过10000结果或offset返回413，新协商过滤时间必须带时区；完整兼容差异见[搜索协议](SEARCH-PAGES.md)。


2026-12-03（UTC）：[目录复制执行与分页 GUI](COPY-EXECUTION.md)复用锁定树和每批256项命名空间锁，274节点实际SQL由1406降至587、子项读取281降至8；完整race回归407通过/3既有跳过（603.175s）。首轮10分钟总超时和一次SwiftUI编译失败均保留；macOS外层容量对齐15分钟，业务期限/断言不变。用户解锁后的最终GUI验证逐字筛选持续聚焦、旧选择清理、100→132增量加载和照片50/50/27、候选50/5；后者合成MOV不证明播放。Universal Release/严格签名/实际归档及七类拒绝通过，私有服务正常关闭。父提交f99de4d全部12项PR原始日志和两条push工作流成功，新提交CI另核对。FILE-009剩余扫描/索引和逐节点成本、其他G10及全部G11继续，延后Review未读、PR未合并。


2026-12-03（UTC）：[文件、版本与上传记录数量配额](METADATA-QUOTAS.md)增加四种按用户的有限默认/管理员CAS策略，覆盖目录/空间根/复制/完成/版本及取消记录，空文件和历史/暂停不能绕过。跨账户任务同时计入发起者与目标所有者；插入后数量锁使取消可绕过迟到初始化的账本锁，原围栏测试不变。首轮416通过/1失败的632.452s保留，修复后完整418通过/3既有跳过（611.782s）；后续限额响应头与客户端提示已再过专项及完整原生12项（192.095s）。Swift126注册/96实际/30跳过、双架构Release/签名/harness/归档七类拒绝和最终GUI上限1保留4项/拒绝新增、上调后5项通过。最终626项范围输入一致，新CI另核对；父442b4e9的12项PR及两条push全成功。审计/命名空间与其他历史治理、聚合IO、G10其他项及全部G11仍开放，延后Review未读、PR未合并。
