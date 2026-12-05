# REST API契约

本稿覆盖当前全部111条注册操作的输入、成功响应、错误和兼容规则，依据实际Handler/DTO/查询及内容交接源码核对。功能基准G10 a2d60ec，当前路由由[Gin实际注册清单](data/routes.json)校验。[源码选集摘要](data/api-source-anchors.json)绑定本次核对的非测试Go/模块文件；选集包含平台/夹具，不是编译器依赖图。不存在统一的success/data包装，以下保留实际HTTP状态、item/items/message等形状；操作覆盖守卫不代替字段语义和真实行为验收。

表内路径从服务器origin开始，已包含固定/api前缀（健康探测例外），不要重复添加；路径中的:id/:user_id等需替换为实际值。数值主键为JSON整数；upload_id、分享码、命令/租约/请求标识是各协议的独立字符串，不与数据库主键混用。下文B为JSON正文、Q为查询参数、H为请求头，未列正文表示该操作不需要正文。示例只使用占位数据，不含可用凭据。

## 传输、身份与共同错误

原生/Agent连接使用HTTPS；AgentTransport和带提取码的分享实际强制TLS，否则426。普通后端也可按配置监听HTTP，部署方须正确配置TLS/入口，不能以客户端拒绝HTTP宣称每个Handler都强制HTTPS。应用不信任任意X-Forwarded-For，登录/公开限流使用实际TCP对端。

用户接口H：`Authorization: Bearer <用户JWT>`；Agent接口H：`Authorization: Bearer <设备credential>`，两者不是可互换Token。JWT每次核对Redis会话归属、SQL认证代次/状态/当前角色与路径策略；具体目标仍另查资源ACL。只有公开健康、登录、匿名分享和独立Agent注册/认证路径不走用户JWT组。管理员接口还需RequireAdmin，AI设置写入也单独要求管理员。

JSON请求使用Content-Type: application/json。各Handler预算不同，不能假定所有接口统一严格解码：Agent及相关敏感写接口用4096字节严格单文档/拒绝未知字段和查询；登录/主要上传/AI请求一般为16KiB，但其他接口按自身实现。未知路由默认404文本`404 page not found`，并非通用JSON错误；没有凭注册GET就承诺HEAD已注册。

| 状态 | 客户端处理原则 |
|---|---|
| 400 | 参数/固定协议/游标非法，修正请求；不同端点的error文字不作为可扩展枚举 |
| 401 | 当前用户会话或设备凭据无效；再认证密码失败也可401，不应一概删除另一种有效身份 |
| 403 / 404 | 权限不足或资源不可见/不存在；部分API用404隐藏资源，不依响应推断所有者 |
| 409 | 版本/角色/源/代次/合同冲突，刷新并重新确认；transfer忙可能带Retry-After:1，不当作完成 |
| 410 | 公开分享到期/次数用尽；已撤销分享通常404 |
| 413 / 416 | 输入/结果规模超限，或Range不满足；分页协商413应改为正确游标模式，416不能无验证拼接 |
| 426 / 429 | 要求TLS / 限流或设备队列满；依对应路径处理，不绕过保护 |
| 503 | 依赖、计量、配置或准入不可用；共享内容校验繁忙带Retry-After:1，保留任务重试 |
| 507 | 逻辑额度、临时磁盘或数量资源不足，不能把所有507都解释成整块磁盘已满 |

多数业务错误为`{"error":"固定说明"}`，部分附code/resource。数量错误固定code=metadata_quota_exceeded，resource及X-CloudNest-Quota-Resource仅四值file_entries/file_versions/retained_upload_tasks/active_upload_tasks；不返回另一账号用量。网络/正文已开始后的流错误通过中断表示，不追加JSON。未知结果应核对原操作，只有明确幂等协议才复用原键重试，不新建副作用。

## 身份、健康与管理员

| 方法/路径 | 输入 | 成功响应及规则 |
|---|---|---|
| POST /api/auth/login | B：username/password必填，正文≤16KiB | 200：token、token_type=Bearer、expires_at、user{id,username,email,is_admin}、server_hosts{request_host,lan_ips}；错密码401、禁用/需恢复403，IP限流429/依赖故障拒绝 |
| GET /api/auth/me | 用户Bearer | 200：user{id,username,email,status,create_time,update_time,is_admin}；自定义业务权限仍保留此自服务路径 |
| POST /api/auth/logout | 用户Bearer | 200：message=logged out；Redis撤销失败503，不能先宣称已撤销 |
| POST /api/auth/logout-all | 用户Bearer，无目标user_id | 200：message；仅当前账户认证代次递增，全部旧会话失效；事务失败503 |
| GET /api/resource/health | 用户Bearer及对应路径权限 | 200：message=protected resource ok；仅证明受保护资源资格，非模型/磁盘/FRP全健康 |
| GET /healthz | 公开，无正文 | 200：status=alive；请求已取消时503/unavailable；Cache-Control:no-store |
| GET /readyz | 公开，无正文 | 200：status=ready或503/unavailable；500ms有界SQL/Redis检查，一秒缓存、单活动探测 |
| POST /api/admin/users | 管理员；B：username/password必填，email、role_name、permissions[{method,path}] | 200：id/username；role_name仅允许user/admin，用户名冲突409；密码不是存储明文 |
| PUT /api/admin/users/:id/permissions | 管理员；B：permissions[{method,path}] | 200：message=permissions updated；替换当前自定义路径策略，不代替目标资源ACL |
| GET /api/admin/metrics | 管理员，无正文 | 200：版本化有界JSON；详细结构见运维契约章节，普通用户403、依赖读取有预算 |

实际定义：[认证Handler](../../cloudnest_go/internal/handler/auth_handler.go)、[管理员](../../cloudnest_go/internal/handler/admin_handler.go)、[路由](../../cloudnest_go/internal/app/container.go)、[健康](../../cloudnest_go/internal/app/health.go)。Token不放URL或通用查询参数，服务器返回lan_ips不代表客户端已经验证可路由或可信。

## 普通文件、目录与列表

File形状：id/user_id/parent_id为整数，filename/file_type为字符串，is_folder/is_deleted为0/1，size为字节整数，storage_id/workspace_id可为null，current_version为整数，create_time/update_time为时间字符串。storage_id出现在响应也不授予直接读取该对象的能力。时间/拍摄日历区别见[数据库设计](03-database.md)。

| 方法/路径 | 输入 | 成功响应及语义 |
|---|---|---|
| GET /api/files | Q：parent_id缺省0；新协议另见下文 | 200：items[File]；仅当前授权目录，完整旧列表超10000要求分页 |
| GET /api/files/recycle-bin | 旧模式无必要查询；新协议另见下文 | 200：items[File]；回收项仍计量，不能当作物理空间已释放 |
| POST /api/files/folders | B：name必填、parent_id缺省0且≥0 | 200：item File；名称/目标非法400、权限403、冲突409、额度507 |
| PUT /api/files/:id/rename | B：name必填 | 200：item File；重名不覆盖，目录/空间根另有规则 |
| DELETE /api/files/:id | 无正文 | 200：message=deleted；移入回收站，不等于物理GC |
| POST /api/files/move | B：非空file_ids[]、target_parent_id≥0 | 200：updated_ids[]；锁内重读整树、目标/后代授权，冲突不发布部分移动 |
| POST /api/files/copy | B：同上 | 200：new_ids[]；新逻辑ID/计量，物理可去重；不赋予额外读权 |
| POST /api/files/batch-delete | B：非空file_ids[] | 200：deleted_ids[]与failed；须检查逐项失败，200不代表每项删除成功 |
| POST /api/files/:id/restore | 无正文 | 200：item File；恢复回收项，仍核对当前目标/名称/空间资格，不能猜测成功名称 |
| DELETE /api/files/:id/permanent | 无正文 | 200：message=permanently deleted；删除相应逻辑元数据，未知对象/租约另行保留 |
| GET /api/files/search | Q：parent_id/name/file_type/media_kind/start_time/end_time/page/limit；新游标另述 | 200：items/media_kind/pagination{page,limit,total}；page缺省1、limit缺省50/最大200，超范围limit回50；不是AI混合检索 |

新目录/回收列表必须显式Q cursor_mode=1，支持单值limit、parent_id、sort、order=asc/desc、name、directories_only=0/1、cursor；未知/重复参数400。limit缺省100/最大200，sort为name/size/modified，回收站parent_id必须0；默认按name排序，响应为`items`及`pagination{mode:"keyset-v1",has_more,next_cursor}`，不返回伪造全库total。游标绑定当前用户/查询/用途及上界，不能跨账号、目录、筛选或搜索用途重用；锚点/期限变化409须刷新。旧模式没有cursor_mode保留完整兼容语义，不静默截断。

目录游标、全局搜索游标、版本before/after与审计分页是不同协议，不能共享token。具体实现：[目录分页](../../cloudnest_go/internal/handler/file_listing.go)、[搜索分页](../../cloudnest_go/internal/handler/file_search_page.go)、[文件操作](../../cloudnest_go/internal/handler/file_handler.go)。

## 分片上传、控制与完成

普通初始化contract_version=1，目标专用版本上传为2，初始化取消围栏为3。客户端不选择计费者、服务器内部task数字ID或候选路径。upload_id是API字符串；chunk.upload_id数据库列是内部数字外键逻辑关联，不能混用。

| 方法/路径 | 输入 | 成功响应 |
|---|---|---|
| POST /api/files/upload/init | B：filename、total_size必填（允许0）、parent_id缺省0、可选upload_id/chunk_size/total_chunks；H可选单个Idempotency-Key | 200：upload_id、transfer_epoch、uploaded_chunks、uploaded_count、status；恢复必须匹配已固定约定 |
| POST /api/files/:id/versions/upload | B：filename、total_size、chunk_size、total_chunks、base_version、comment；H单个Idempotency-Key按目标绑定协议 | 200：同初始化并附kind=file_version/file_id/base_version目标身份；只绑定本次目标/base_version，不接收storage_id或quota_user_id |
| POST /api/files/upload/cancel-initialization | H：一个非空Idempotency-Key；B空或{}，严格无额外字段/文档 | 200：upload_id/status；若已经完成可有item及版本绑定；取消必须持久确认，未知键需要创建围栏记录，数量超限可507 |
| POST /api/files/upload/chunk | multipart/form-data，前三个字段upload_id/chunk_index/chunk_md5，随后唯一文件part名chunk；H：匹配X-Upload-Epoch | 200：message=chunk uploaded；实际确认，元信息/索引/MD5/精确末片/重复part/额外内容不符拒绝 |
| GET /api/files/upload/progress | Q：upload_id | 200：upload_id/transfer_epoch/status/uploaded_count/total_chunks/uploaded_chunks/missing_chunks/progress，适用时附版本绑定 |
| POST /api/files/upload/pause | B：upload_id、非负expected_epoch | 200：upload_id/status/transfer_epoch/expires_at及适用的版本绑定；代次CAS控制 |
| POST /api/files/upload/resume | B：同pause | 200：同上；续传使用返回的新epoch，不让旧队列隐式取得新身份 |
| POST /api/files/upload/cancel | B：upload_id | 200：status=3/message=upload canceled；仅本人，已完成不能当作取消；重复终态按原协议幂等 |
| POST /api/files/upload/complete | B：upload_id、parent_id；H匹配X-Upload-Epoch（未完成任务） | 200：item File；重放原持久回执，不保证文件当前仍存在、不重新授予读取能力 |

初始化键仅在相同用户/相同请求意图下复用，换参数/目标不得重用。任务状态0运行、1完成、2暂停、3取消、4过期。X-Upload-Epoch无头仅兼容epoch0；单个非负整数必须匹配当前代次，暂停/恢复后旧分片/首次完成拒绝。已完成回执重放在读取持久结果后返回，不必重新上传或获得新代次。

最大单片64MiB、16384片、总文件1TiB，非空片数严格按ceil(total/chunk)，末片精确大小；限制是协议上限，不是实测过1TiB。空文件为total_size=0/total_chunks=0/有效正chunk_size，不发送chunk，走正常complete。multipart元数据每项≤1024字节，任务未知前总帧预算64KiB，确定任务后为精确分片+64KiB；无文件名/乱序/重复或额外part拒绝。分片MD5沿兼容协议，最终对象SHA-256另行完整验证。

初始化成功不预留最终文件/版本数量名额；完成时仍可能507。版本任务计费目标所有者，上传记录同时计发起者/所有者，取消/暂停不删除历史绕过保留上限。旧contract_version=0任务不自动获得预留/认领旧分片；旧缺失完成回执不能从同名文件猜出结果。503/409需区分暂忙、失效与结构/回执异常，不能一律重新初始化。

相关实现：[分片](../../cloudnest_go/internal/handler/upload_chunk.go)、[控制](../../cloudnest_go/internal/handler/upload_control.go)、[版本上传](../../cloudnest_go/internal/handler/version_upload.go)、[持久回执](../../cloudnest_go/internal/service/contract/upload_receipt.go)。

## 下载、预览与内容身份

| 方法/路径 | 输入 | 成功响应 |
|---|---|---|
| GET /api/files/:id/download | 用户Bearer；可用Range/If-Range及标准条件头 | 200或206附件流；普通文件，返回完整内容身份，当前资源授权 |
| GET /api/files/:id/versions/:version/download | 当前文件读权及指定已核验版本 | 200/206版本流；不能靠未知旧storage来源取字节 |
| GET /api/files/:id/download-zip | 当前目录/后代读权 | 200/206实际ZIP流；全部资格/预算/构建通过才开始，不把失败半包当完成 |
| POST /api/files/batch-download | B：file_ids[] | 200/206 ZIP流；源授权与归档预算独立核对 |
| GET /api/files/:id/stream | 当前文件读权，适用视频类型与可选Range | 200/206实际媒体字节；不是任意本地路径读取 |
| GET /api/files/:id/thumbnail | 当前文件读权；Q：size缺省256，有效64…1024，其余回256 | 已验证缩略图流；缓存不能绕过资源身份和授权 |
| GET /api/files/:id/preview | 当前文件读权 | 文本200 JSON{file_id,filename,type:"text",content,truncated}，最多1MiB；受支持inline/Office为实际字节流，Office带X-Preview-Strategy:office-inline；不支持400 |

强ETag为`"sha256-<完整对象十六进制摘要>"`，Repr-Digest使用完整表示SHA-256的结构化base64；部分响应不能拿它当“仅本段”的摘要。Cache-Control为private,no-store,no-transform。不同/重复/非精确If-Range会移除Range安全重发200，而不是沿旧内容拼接；客户端必须检查状态、Content-Range/长度和原强ETag，最终整文件验证后再原子保存。

条件响应可能304/412，不满足Range可416；公开分享304/416不扣次，实际准入200/206才事务计数。服务端先验证完整对象和同FD身份，Range并不降低到只验证一段。共享校验繁忙503/Retry-After:1发生在正文前，已开始流失败会中断。源码：[内容身份](../../cloudnest_go/internal/handler/download_identity.go)。原生完整恢复证据见[传输报告](08-transfer-report.md)。

## 协作空间、单文件授权与版本

以下均需用户Bearer和当前目标资格。空间成员接口不能转让owner；空间owner可管理admin/member/viewer/editor，空间admin仅管理member/viewer/editor。文件所有者管理显式协作者，普通可读者仅能看名单；空间文件不走单文件转授权旁路。

| 方法/路径 | 输入 | 成功响应及冲突 |
|---|---|---|
| POST /api/workspaces | B：name必填且去空后非空 | 200：item{id,name,owner_id,root_file_id,create_time}；空间/真实根/所有者成员/审计一起提交 |
| GET /api/workspaces | 无必要Q | 200：items[{id,name,owner_id,root_file_id,role,create_time}]；旧root_file_id可null，不回退个人根 |
| GET /api/workspaces/:id/members | 当前空间成员 | 200：items[{user_id,username,role}] |
| POST /api/workspaces/:id/members | B：user_id或username、role必填、可选create_only | 200：message；create_only不覆盖已有成员，冲突409 |
| PUT /api/workspaces/:id/members/:user_id | B：role必填、可选expected_role | 200：message；旧角色变化409，目标不存在404，无权403 |
| DELETE /api/workspaces/:id/members/:user_id | B可选expected_role，兼容空正文 | 200：message；当前角色条件不符409，不移除空间所有者 |
| GET /api/files/:id/collaborators | 当前文件可读者 | 200：items[{user_id,username,permission}] |
| POST /api/files/:id/collaborators | 文件所有者；B：user_id或username、permission=read/write、create_only及expected_permission可选 | 200：message；不能授权自己，旧条件变化409，非法400，无权403 |
| DELETE /api/files/:id/collaborators/:user_id | 文件所有者；B可选expected_permission，兼容空正文 | 200：message；撤销匹配历史重复授权，条件不符409 |
| POST /api/files/:id/versions | B：storage_id、base_version必填，comment、size、file_type可选 | 200：item FileVersion；仅接受调用者有资格的自有有效来源，实际大小核对，旧base409/非法来源403 |
| GET /api/files/:id/versions | 旧模式无Q；分页Q见下文 | 200：file_id/current_version/items[VersionRow]，分页另有page |
| POST /api/files/:id/versions/:version/restore | B：base_version正整数 | 200：item FileVersion；以指定已核验内容追加新版本，不倒改历史，源/权限/基线冲突拒绝 |

FileVersion为id/file_id/version/storage_id/size/comment/create_user/create_time/source_verified/file_type；VersionRow另给username，size/create_user可null。列表source_verified不能被客户端改成true获取读取权。列表分页使用page_size=1…100，before_version或after_version至多一个，并携带首次返回的snapshot_version；纯首请求不自带snapshot，后续快照必须匹配。响应page{size,snapshot_version,has_older,has_newer}，无Q旧模式仍完整倒序。未知/重复/非规范整数参数400，当前版本变化409，读取历史同样核对资源。

定义：[协作Handler](../../cloudnest_go/internal/handler/collaboration_handler.go)、[协作返回类型](../../cloudnest_go/internal/service/contract/collaboration_repo.go)、[版本分页](../../cloudnest_go/internal/service/contract/version_history_page.go)。新客户端上传版本优先走目标专用上传票据，兼容storage_id接口不等于任意对象能力。

## 分享与匿名接收

| 方法/路径 | 输入 | 成功响应 |
|---|---|---|
| POST /api/files/:id/share | 当前用户/源资格；B可空：expire_hours、passcode、max_downloads | 200：share_code/expire_time/requires_passcode/max_downloads/access_url；access_url为相对公开详情路径，不含提取码 |
| GET /api/shares | 用户Bearer | 200：items为所有者分享记录/可读时名称及requires_passcode；不返回提取码哈希 |
| DELETE /api/shares/:code | 用户Bearer，分享撤销资格 | 200：message；之后匿名旧链接404，不撤销已交付给他人的字节 |
| GET /api/public/shares/:code | 匿名；有提取码时H：X-Share-Passcode，必须TLS | 200：share_code/expire_time/requires_passcode/max_downloads/download_count/file{id,filename,is_folder,file_type,size,create_time} |
| GET /api/public/shares/:code/download | 匿名及同样提取码H；可用内容条件/Range | 200/206文件或目录ZIP流；完整身份与下载计数规则见下文 |

expire_hours允许0…8760，0永不过期，省略沿已有设置行为；max_downloads为0…1000000，0不限；非空passcode为6–72可见ASCII，仅存bcrypt。码放HTTPS头，不能从URL传入；错/缺码403及share_passcode_required，不提供详情；到期410、次数用尽410/share_download_limit、撤销404。公开详情与下载各按实际TCP源IP共享Redis预算60/20次每分钟，跨链接累计，不信任任意转发头。

详情不扣次；内容验证后在200/206准入前事务计一次，最后额度并发只允许正确数量成功。304/416、权限/资源繁忙等拒绝不扣；每个206分别计，已开始后断线仍计数，分段恢复可能需要多次额度。下载发出前复查分享/源/分享者当前读取权。匿名响应private/no-store/no-transform及Referrer-Policy:no-referrer，客户端不得附带登录Bearer或把提取码写入链接/持久日志。定义：[分享Handler](../../cloudnest_go/internal/handler/file_handler.go)、[分享契约](../remediation/G06-PUBLIC-SHARES.md)。

## AI检索、索引和生成

这些路径需用户身份和对应文件/空间权限。API返回真实检索来源，不把关键词结果叫作语义命中；重建/推理不是任意管理员代替所有者读私有源。

| 方法/路径 | 输入 | 成功响应及特有错误 |
|---|---|---|
| GET /api/ai/search | Q：keyword/file_type/location/landmark/start_time/end_time/tag_only/page/limit | 200：items及pagination{page,limit,total}；page缺省1，limit缺省20/最大100，传统内容/元数据关键词筛选 |
| POST /api/ai/search/nl | B：非空question、page、limit，≤16KiB | 200：items、pagination、nl_plan{source,query}、retrieval{mode,warnings,window_limited,window_size:200,rerank}；非法400、暂时不可用503 |
| GET /api/ai/index | Q：after_id、limit缺省50（服务限定1…100） | 200：items[IndexStatus]、next_after_id、has_more；当前可见资源，固定有界游标 |
| GET /api/ai/index/:id | 文件id | 200：item IndexStatus；无权/不存在均404，不泄漏任务内容 |
| POST /api/ai/index/rebuild | B：1…100项items[{file_id,generation}]，file_id正数/generation非负且不重复，≤16KiB | 202：items/status=queued；代次CAS不符409、非法400、索引服务故障503 |
| POST /api/ai/ocr | B：file_id必填；可选location/landmark/captured_at/tags/description，≤16KiB | 200：item元数据、exif、doc_summary、has_text、model/model_digest；来源/权限/内容/模型边界均严格验证 |
| POST /api/ai/summarize | B：file_id必填，max_points可选，≤16KiB | 200：item{file_id,filename,summary,truncated,max_points,model}；max_points非1…20则6；源变409，撤权403，模型/提取失败不发布成功历史 |
| POST /api/ai/assistant/ask | B：非空question，≤16KiB | 200：item{answer,model,guide_doc_loaded}；提供方失败502，不执行答案中的指令 |
| POST /api/ai/assistant/settings | 当前管理员；B：setting_key/setting_value必填、description可选，≤4096字节 | 200：message；写白名单设置并审计，不是模型自动执行；非法键/值400、非管理员403 |

IndexStatus：file_id、filename、generation、status、attempts、error_code、available_at/updated_at/indexed_at（可null）、source_current/indexed_current、chunk_count；没有工作租约token、私有路径或原文。generation属于持久意图，重建请求使用已读代次。完整枚举与诊断由状态接口固定码提供，不能将模型原文作为code。

混合查询question去空后需有效UTF-8且≤4096字节，page≤10000，limit非法范围回20。结果item包含文件身份及snippet、snippet_offset_basis=extracted_text_runes、snippet_start_rune、chunk_ordinal、index_generation、match_sources、score；适用时有semantic_score/rerank_score、extraction_kind、vision_model/digest、tags/description/has_ocr_index、captured_at_local/capture_offset/capture_time_basis。score是RRF融合排序值，不是概率；total是保留窗口数，window_limited不可忽略。nl_plan.query解释确定性条件，不是任意SQL。

embedding失败明确keyword_fallback/embedding_unavailable，模型缺失不自动下载或返回伪向量。可选重排失败保留RRF原序及尾部；阈值、窗口和实际质量限制见[AI报告](06-ai-report.md)。OCR/摘要错误包括413提取上限、422不能提取、502模型输出/提供方问题、503解码器/提取依赖或准入/期限、409源变化/完整性；不是所有“AI失败”都属于网络或密码。captured_at_local表示EXIF相机日历，不能与上传UTC列混用。

定义：[AI Handler](../../cloudnest_go/internal/handler/ai_handler.go)、[索引接口](../../cloudnest_go/internal/handler/ai_index.go)、[状态DTO](../../cloudnest_go/internal/service/contract/ai_index.go)、[混合结果构造](../../cloudnest_go/internal/service/ai_hybrid.go)。

## FRP管理平面

本节为用户Bearer接口，设备/服务器资格在事务内核对，管理员也不能把别人的私有服务器挂到另一个所有者设备。标注TLS的端点经过AgentTransport，明文426；敏感JSON写入使用4096字节严格单文档及未知字段拒绝。设备/映射的兼容CRUD保留原JSON读取方式，不能笼统称所有端点都严格解码。

| 方法/路径 | 输入 | 成功响应及特有规则 |
|---|---|---|
| POST /api/frp/servers | TLS；B：name/server_addr/server_port/tcp_start/tcp_end/http_port/https_port、token（新增必有，可为空字符串）、可选enabled | 200：item ServerView；服务器身份/策略冲突409、配置密钥不可用503 |
| PUT /api/frp/servers/:id | TLS；B同新增但token可省略，含expected_revision_id | 200：item ServerView；必须基于当前revision，旧版本409；追加不可变revision，不改历史 |
| GET /api/frp/servers | TLS；Q：after_id缺省0、limit缺省50 | 200：items[ServerView]/next_after_id；不含token或密文 |
| GET /api/frp/servers/:id | TLS，服务器读取资格 | 200：item ServerView |
| GET /api/frp/reservations | TLS；Q：device_id缺省0、after_id缺省0、limit缺省50 | 200：items[Reservation]/next_after_id；持久占用不是在线证明 |
| POST /api/frp/devices | B：device_name必填、device_ip可选 | 200：item Device；归属当前用户 |
| GET /api/frp/devices | Q：status可选0/1、retired可选0/1 | 200：items[Device]；当前所有者或相应管理资格，退役资料需显式范围 |
| GET /api/frp/devices/:id | Q：retired可选0/1 | 200：item{device:Device,mapping_count,latest_config_time} |
| PUT /api/frp/devices/:id | B：device_name/device_ip/status/clear_device_ip，可选expected{device_name,device_ip,status} | 200：item Device；显式clear与缺省不修改不同，旧内容409 |
| DELETE /api/frp/devices/:id | 无正文 | 200：message=retired/retired=true/reservations_retained=true；不删除历史或假定离线隧道停止 |
| POST /api/frp/mappings | B：device_id/local_port必填；server_id、remote_port、domain、status可选 | 200：item Mapping；资源冲突409，无权403，非法400，不自动部署 |
| GET /api/frp/devices/:id/mappings | 设备读取资格 | 200：items[Mapping] |
| PUT /api/frp/mappings/:id | B：local_port/remote_port/domain/status可选，expected内容基线可选 | 200：item Mapping；server_id一旦写入请求即400（不可变）；旧内容409 |
| DELETE /api/frp/mappings/:id | 无正文 | 200：message=deleted；只移除映射资料，运行占用/配置历史保留 |
| POST /api/frp/configs/preview | TLS；B：device_id、server_id/server_revision_id；兼容server_addr/server_port/token | 200：device_id/config_text/config_text_redacted=true；仅脱敏预览，不保存、不执行 |
| POST /api/frp/configs/save | TLS；B同preview | 200：item PublicConfig；保存加密版本，不直接部署 |
| GET /api/frp/devices/:id/configs | 设备读取资格 | 200：items[PublicConfig]，按历史排序 |
| POST /api/frp/configs/:id/rollback | 无正文，配置复制资格 | 200：item PublicConfig；复制历史为新记录，不覆盖旧版本，不自动部署 |
| GET /api/frp/devices/:id/status | 设备读取资格；TLS才返回扩展运行诊断 | 200：item{online,last_heartbeat,last_error,client_version,updated_at,current_config_id,runtime?,runtime_proxies?} |
| POST /api/frp/devices/:id/enrollment | TLS；B：password（当前用户再认证） | 201：device_id/enrollment/expires_at；一次码只安全交付，错再认证401不是用户JWT必已失效 |
| POST /api/frp/devices/:id/credential/revoke | TLS；B：password | 204无正文；独立设备能力失效，不以此推断未知frpc必已停止 |
| POST /api/frp/devices/:id/commands | TLS；B：request_id/action/config_id | 200：item Command及command_id；相同request_id仅重放相同动作/参数/身份代次 |
| GET /api/frp/devices/:id/commands | TLS；Q：limit缺省20、最大100 | 200：items[Command]；非正/非法limit400，过大截到100 |
| POST /api/frp/devices/:id/deploy-config | TLS；H：Idempotency-Key；B：可选config_id | 200：command_id/device_id/config_id/message=command queued；兼容路由也进入持久队列 |
| POST /api/frp/devices/:id/reload | TLS；H：Idempotency-Key；B：同兼容形状但reload不接受非零config_id | 200：同入队回执；不表示frps已注册或应用可达 |
| POST /api/frp/devices/:id/status/report | 退休旧协议，仍经过用户身份组 | 403：code=agent_credentials_required/error；不更新旧假在线 |
| GET /api/frp/devices/:id/commands/next | 同上 | 403同固定错误；不再Redis LPop |
| POST /api/frp/commands/:command_id/result | 同上 | 403同固定错误；改用独立Agent回执路径 |

ServerView：id/user_id/revision_id/name/server_addr/server_port/tcp_start/tcp_end/http_port/https_port/enabled/token_configured/created_at；读取不包含token或加密正文。新增expected_revision_id必须0、token字段必须存在（null不构成存在），已登记server_addr/server_port不可编辑；编辑token省略/null保留、非空替换、空字符串显式清除，不能把界面脱敏值回传当新秘密。地址、端口范围和当前映射/占用共同校验。

Device：id/user_id/device_name/device_ip/status/create_time/retired_at（未退役为null）；Mapping：id/server_id/device_id/local_port/remote_port/domain/status/create_time。Mapping.expected包含device_id/server_id/local_port/remote_port/domain/status的已读值。登记服务器作用域server_id>0时，domain为空为TCP并核对范围；domain非空的HTTP/HTTPS映射remote_port应为0，HTTPS用https://主机标记，普通主机/可规范化http://为HTTP；省略TCP remote_port按该范围分配。server_id=0是旧全局语义，不能套用新作用域0端口规则。删除/编辑资料不会释放可能运行的旧资源，冲突不可用抢占监听解决。

PublicConfig为id/device_id/create_time/server_id/server_revision_id/config_text（空字符串）/config_text_redacted=true；预览的脱敏正文与保存/历史中完全隐藏正文不同。server_id与revision限定已有服务器配置生成，兼容内联服务器字段不能覆盖已登记身份策略。未启用/无映射/旧不可信配置/密钥缺失分别拒绝，不能将保存200当部署完成。

Reservation为id/owner_id/device_id/reference/config_id/server_id/kind/resource/reconciled_at?，不含设备凭据代次ID。Command为command_id/device_id/request_id/action/config_id/config_sha256/status/attempts/expires_at/created_at/result_code及可选lease_expires_at/completed_at/diagnostic/diagnostic_proxies；用户历史不返回claim_id/lease_id/设备秘密。

request_id、claim_id和命令/租约ID采用32个小写十六进制字符。动作只允许deploy_config/start/stop/reload/diagnose/forget_config；非deploy的config_id须0。队列上限32、命令24小时、最多5次领取，租约60秒；队列满429、注册/状态冲突409、配置不可用503。stop保留恢复配置和占用；forget_config近期可信协议/排他队列与首次有效回执才释放正确代次资源。历史回执不会释放新部署，详情见[FRP报告](07-frp-report.md)。

定义：[管理Handler](../../cloudnest_go/internal/handler/frp_handler.go)、[服务器Handler](../../cloudnest_go/internal/handler/frp_server.go)、[ServerView](../../cloudnest_go/internal/service/contract/frp_server.go)、[命令Handler](../../cloudnest_go/internal/handler/agent_command_handler.go)。

## Agent独立协议

这些路径不使用用户JWT中间件；除兑换一次码外均以设备Bearer认证，必须TLS。正文≤4096字节、严格单JSON、未知字段/尾随文档/查询参数拒绝，返回Cache-Control:no-store。设备凭据不放URL/参数日志，不同身份代次不能续租/确认旧能力。

| 方法/路径 | 输入 | 成功响应 |
|---|---|---|
| POST /api/agent/enroll | B：enrollment一次码 | 201：device_id/credential；安全持久化，丢失响应需重新申请一次码，不重复消费 |
| POST /api/agent/heartbeat | 设备Bearer；B：client_version、可选runtime Report | 200：device_id/received_at、适用的upstream_tcp_v1/runtime_status_v1/proxy_status_v1能力标记 |
| POST /api/agent/commands/claim | 设备Bearer；B：claim_id | 200：{command:Command,lease_id}；无命令204，调用者先持久claim意图，不把204当配置已清除 |
| POST /api/agent/commands/:id/renew | 设备Bearer；B：lease_id | 200：lease_expires_at；身份/活动租约不符拒绝 |
| POST /api/agent/commands/:id/config | 设备Bearer；B：lease_id | 200：config_id/config_text/sha256；仅有效deploy_config租约，正文含秘密，不能交给用户历史接口/日志 |
| POST /api/agent/commands/:id/result | 设备Bearer；B：lease_id、success（必须存在，包括false）、code、可选diagnostic Report | 204无正文；先落本地结果再回执，重复/旧代次按固定租约与幂等规则核验 |

结果success=true时code只能ok；false时仅config_invalid/start_failed/stop_failed/reload_failed/diagnostic_failed/internal_error。带diagnostic还须与registered成功状态或diagnostic_failed失败组合一致，且对应动作/配置核验通过。认证/再认证失败401，资源不可用404、状态/未注册409、队列429、配置/命令服务503；固定错误不包含原始frpc日志。配置响应SHA-256需Agent核对后严格白名单解析，不直接执行下发YAML。客户端不能传任意二进制路径、shell或附加参数给服务端命令。

Report含state/config_id/observed_at/expected/registered/failed/pending及可选proxy_states/upstream_states。计数0…512，时间和状态组合严格核对；registered要求全部预期代理注册，starting/degraded/stopped/unavailable有各自计数规则。两种states在JSON为base64字节，按配置位置每项两bit、低位优先；代理0待定/1注册/2失败，3保留非法；上游0未知/1可达/2不可达，尾部位必须0。upstream_states仅runtime心跳可用，命令diagnostic回执拒绝此上游位图；旧Agent可仅报聚合，不推断逐项已验证。用户响应ProxyView是从已存配置派生的mapping_id/state/upstream_tcp元数据，不是客户端任意URL/原始日志。

心跳和执行成功仍不等于真实TCP/HTTP/HTTPS上游响应。凭据轮换/撤销、重新注册和未知运行占用的恢复语义见[独立身份和进程边界](07-frp-report.md)。定义：[身份Handler](../../cloudnest_go/internal/handler/agent_handler.go)、[诊断结构](../../cloudnest_go/internal/agentstatus/report.go)、[命令存储/验证](../../cloudnest_go/internal/agentcommand/manager.go)。

## 照片与Live Photo

照片分类复用文件搜索media_kind=image和live_photo_motion；Live Photo关系是两份真实源的关联，不代替读取/修改权。以下均需用户Bearer，bind/unbind检查两源写权，查看检查两源读权。

| 方法/路径 | 输入 | 成功响应 |
|---|---|---|
| POST /api/live-photos/bind | B：不同且正整数image_file_id/video_file_id | 200：item LivePhotoView；非法类型400、无权403、冲突409 |
| POST /api/live-photos/auto-bind | B：parent_id（可为0）或非空file_ids[]，至少一种 | 200：summary{total_candidates,created,skipped}/created_items/skipped_items；检查源变化409，不将skipped当新建成功 |
| DELETE /api/live-photos/:id | 关系id，无正文 | 200：message=unbound；不删除两份原文件 |
| GET /api/live-photos/:id | 关系id | 200：item LivePhotoView；无源资格拒绝 |
| GET /api/live-photos | Q：parent_id≥0、page缺省1、limit缺省20/最大100 | 200：items[LivePhotoView]及pagination{page,limit,total}；过大limit截100，页码溢出400 |
| GET /api/files/:id/live-photo | 原文件id | 200：item null或LivePhotoView并附file_role；无关联不伪装成404，源无权仍拒绝 |

LivePhotoView：id/image_file_id/video_file_id/create_time及image_file/video_file。嵌套SimpleFile包含id/filename/parent_id/file_type/current_version/size/user_id/create_time/update_time，不是完整File。自动绑定按同目录/同主干和受支持图片/MOV规则，真实媒体解码/播放由客户端另做验证。源码：[媒体Handler](../../cloudnest_go/internal/handler/live_photo_handler.go)。

手动新建与自动绑定的created_items均返回事务内重新读取的数据库创建时间，与随后详情一致；该时间不代表照片拍摄时间，不改历史记录或相机EXIF。修复前零时间响应及修复后真实数据库/原生验证见[绑定时间记录](../remediation/LIVE-PHOTO-CREATE-TIME.md)。

## 设置、容量与业务审计

| 方法/路径 | 输入 | 成功响应及能力协商 |
|---|---|---|
| GET /api/settings | Q：scope空或system；新数量设置必须scope=system&metadata_quotas=1 | 200：items[Setting]；system模式另有conditional_writes:true/metadata_quotas标记，旧调用不混入新数量键 |
| PUT /api/settings | 当前管理员；B：items[{setting_key,setting_value,description}]、可选expected映射 | 200：message=settings updated；当前值不符409、白名单/值非法400，审计与写入原子提交 |
| GET /api/settings/permissions | Q：all=1需管理员，否则本人 | 200：scope/roles/user_roles/workspace_roles/file_permissions |
| GET /api/settings/rate-window | 当前用户，无目标user_id | 200：item{enabled,start,end,source,expected}，仅个人时间窗口，不包含速率值 |
| PUT /api/settings/rate-window | B：enabled可选（缺省true）、start/end、expected可选 | 200：message=rate window updated；启用时HH:MM有效，条件变化409；不修改其他账户 |
| GET /api/storage/overview | 当前用户，无目标user_id | 200：item StorageOverview；计量不可用503，不伪造零用量 |
| GET /api/operation-logs | Q：action/status/start_time/end_time/page/limit/all/cursor_mode/before_id/after_id/snapshot_id | 200：items[OperationLog]及旧pagination或新cursor结构，见下文 |
| GET /api/operation-logs/export | Q同筛选/范围协议、limit默认/最大5000 | 200/206有完整身份的text/csv流及范围回执头；先有界构建再发送，不能拿JSON错误当CSV |

Setting：id/setting_key/setting_value/description，scope=system为公开白名单键；空scope管理员可读管理范围，普通用户仍受白名单。expected是键到旧字符串或null的映射，null表示预期不存在，不代表删除。未协商metadata_quotas能力的旧原生客户端保持原键集；新客户端不能因为旧服务忽略参数就假定数量策略已启用。当前四种数量键/default/max见[核心设计](04-core-design.md)和[数量协议](../remediation/METADATA-QUOTAS.md)。

StorageOverview包括used_bytes/total_bytes/remaining_bytes/usage_percent/has_quota/quota_source/reserved_bytes/available_for_upload_bytes/active_bytes/recycle_bytes/history_bytes/unmetered_references/accounting_policy。remaining未扣有效预留，available_for_upload再扣；has_quota=false时不能把数值0误判为禁止上传。used是逻辑保留内容，不是物理盘或全部未知历史；accounting_policy为retained_file_objects_v1。

OperationLog为id/user_id/file_id/action/status/detail/client_ip/create_time，user_id/file_id可null。旧page模式page缺省1、limit缺省50/最大200，响应items/pagination{page,limit,total}；新cursor_mode=1响应items/scope/user_id/pagination{limit,total}/cursor{snapshot_id,next_before_id,next_after_id}，before/after与snapshot是审计数字范围，不是文件游标。默认本人，all=1在新协议需当前管理员；旧兼容行为不能被用作越权能力。新记录不混入已读上界，历史记录保留策略变化也不保证永久快照。

时间筛选遵循端点支持的时间格式和起止有效性，非法400；不要把照片EXIF日历当作审计UTC。CSV按筛选/上界导出有界范围，可能截断，不只输出当前界面页。最大5000行/16MiB，公式文本做保护。回执头：X-CloudNest-Audit-Scope/User/Snapshot/Rows/Truncated/Timezone（UTC），正文另有强ETag/Repr-Digest/长度；客户端核对范围、行数、截断和SHA后才保存，不因HTTP200忽略截断。未知列/原始私有错误不由日志接口无限输出。

定义：[设置Handler](../../cloudnest_go/internal/handler/settings_handler.go)、[容量返回类型](../../cloudnest_go/internal/service/storage_service.go)、[审计Handler](../../cloudnest_go/internal/handler/file_handler.go)、[CSV导出](../../cloudnest_go/internal/handler/operation_log_export.go)。

## 管理员运行指标结构

GET /api/admin/metrics已在前表列出，响应version=1、instance_started_at及http/mysql/redis/runtime四组。http含completed_requests/in_flight/aborted_handlers/response_bytes/responses/duration_seconds_sum/duration_buckets，桶为upper_bound_seconds（末桶可null）及count。响应分类固定，不以任意路径/用户/文件名作为标签。

mysql含available/max_open_connections/open_connections/in_use/idle/wait_count/wait_seconds；redis含available/total_connections/idle_connections/pending_requests/wait_count/timeouts/wait_seconds；runtime含goroutines/heap_objects_bytes/runtime_mapped_bytes/gc_cycles。计数为实例内累计，重启重置，started区分实例；Go堆/运行时映射不等于整个进程RSS或模型内存。available表示能取得对应统计对象，不是再次执行了依赖健康探测。指标读取不遍历业务数据/推理，认证前有500ms预算，无保护代理不得公开。源码：[运行指标](../../cloudnest_go/internal/app/runtime_metrics.go)。

## 搜索、版本身份与兼容补充

普通搜索旧响应items/media_kind/pagination{page,limit,total}，page默认1、limit非法范围回50（上界200），media_kind仅空/image/live_photo_motion，parent_id非负；旧完整结果超10000明确413，不静默返回前缀。游标模式显式cursor_mode=1，单值cursor/limit/parent_id/name/file_type/media_kind/start_time/end_time，兼容首请求page仅能1且不得与cursor同用；时间必须RFC3339Nano、≤64字节并归一UTC。响应items/media_kind/pagination{mode:keyset-v1,limit,has_more,next_cursor}，没有全库total。未知/重复参数400，查询/身份/上界绑定，过期/变化409需刷新。

缩略图size缺省256，只有64…1024有效整数生效，其他回256；源必须当前可读图片，目录/非图400。输出实际验证的缩略图强身份，内部不可变缓存键不是用户授权。客户端若要固定某个文件版本用于预览/下载，应使用确认过的版本下载路径和内容验证，不能把当前可变:id URL当作永久版本；同一资源已开始的读取与后续撤权/修改有独立窗口。

新协议通常保留旧路径、增量字段或明确能力协商，但安全收紧不会为旧客户端放开：明文存储密码、任意版本storage来源、旧上传任务、无epoch迟到请求、旧JWT设备执行都明确拒绝。未声明幂等的创建/历史追加若响应丢失，先刷新核对，不能随意重试造成重复。客户端应按状态/固定code/白名单响应头提示，不显示任意远端错误正文或泄漏秘密。

## 最小请求/响应示例与验收

以下为协议形状示例，值均为占位；不是刚执行的真实HTTP收据：

```http
POST /api/files/folders HTTP/1.1
Authorization: Bearer <user-session>
Content-Type: application/json

{"parent_id":0,"name":"答辩样例"}
```

成功200为`{"item":{...File字段...}}`，同范围重名409；这不是201或统一data包装。一个空文件上传先init total_size=0/total_chunks=0，保存返回upload_id/epoch，不发multipart chunk，再complete；非空multipart必须先发三个元数据part再chunk。暂停响应的新epoch须持久保存，下载续传还须检查206/原强ETag及精确Content-Range，任何一处不符都不能拼接。

```http
POST /api/ai/search/nl HTTP/1.1
Authorization: Bearer <user-session>
Content-Type: application/json

{"question":"找出讨论数据库迁移方案的文档","page":1,"limit":20}
```

成功200同时查看items/snippet/match_sources及retrieval.mode/warnings/window_limited，空结果与模型降级不是同一种状态。用户管理命令返回command_id只证明入队；随后读Command终态/Report并实际访问随机上游才能证明FRP闭环。

实际契约验证来自真实MySQL/Redis/TLS的集成测试、原生Core调用和各错误/并发反例，见[G10验收](../remediation/G10-ACCEPTANCE.md)、[G11基础CI](data/foundation-ci.json)及专题报告。路由一致性命令从真实Gin注册比较全部method/path，不访问业务依赖；文档操作覆盖守卫只能查缺失/重复/非法键和非空说明，不能证明所有字段/业务行为。本稿操作键与实际清单已逐项核对，字段/来源检查及精确CI各记录实际范围。完整连续演示、全Goal最终审计及延后正式Review仍须分别执行，不能用111行匹配证明全部工作完成。

补充返回类型：分享所有者items含id/file_id/user_id/share_code/max_downloads/download_count/expire_time/create_time/file_name/requires_passcode，file_id/user_id/expire_time/file_name可null；不含passcode_hash。OCR的item元数据为id/file_id/tags/description/ocr_text/create_time，EXIF另含latitude/longitude/altitude/captured_at/capture_offset/capture_time_basis/camera_make/camera_model。

权限汇总scope为{all,current_uid}；roles为{id,role_name,description}；user_roles为{user_id,username,role_id,role_name}；workspace_roles为{id,workspace_id,user_id,role}；file_permissions为{id,file_id,user_id,permission}。此汇总用于当前可见管理数据，不授予对应文件读取能力。CSV字段顺序id,user_id,file_id,action,status,detail,client_ip,create_time，空外来键为空字符串，时间格式为UTC年月日时分秒；分页/导出都不修改历史行。
