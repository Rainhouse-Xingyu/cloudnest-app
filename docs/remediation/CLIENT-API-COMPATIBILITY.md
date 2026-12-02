# 现有 Apple 客户端 API 权限兼容性核对

2026-10-21，以冻结的 iOS 客户端真实 Swift APIEndpoint 声明/调用为依据。未新增 iOS 功能，也未把尚未构建的 macOS 工程当作已支持。

共 57 组不同方法/路径：51 个普通业务、1 个自身会话、1 个公开登录、3 个必须管理员、1 个需要显式授权的权限汇总。所有路径都在实际 Gin Router 注册。来源与权限预期保存于 `cloudnest_go/internal/middleware/testdata/apple_client_routes.json`，每条有 Swift 文件和行号；两个 Go 契约测试分别核对真实路由注册与默认权限策略。该快照不是完整端到端业务测试。

## 规则和兼容性结果

- `GET /api/auth/me`、`POST /api/auth/logout` 及新增 `POST /api/auth/logout-all` 属于经过认证的用户自身会话操作，无需额外业务路径授权。仍先校验签名、有效期、Redis 会话归属和当前账号状态；不会放行未知/扩展 auth 路径。
- 自定义权限仍替换默认业务授权集合，并保留方法/具体路径/已有通配符语义。仅授予 GET files 不会附带 settings 或文件写权限。
- 新 JWT 的 JTI 使用 crypto/rand 生成 32 字节并以 base64url 编码。同一时间戳的 128 次签发均有独立 ID；真实重复登录与单会话注销测试验证 Redis 隔离。JWT 对客户端仍为不透明字符串，登录 JSON 字段、Bearer 头、日期表示均保持兼容。旧的已签名且在 Redis 有效的无 JTI/无版本会话，在账号 auth_version 为 0 时仍按原有效期处理；密码重置或退出全部会话递增版本后立即拒绝后续认证请求。新增 JTI 不是撤销旧会话，部署密钥轮换要求仍有效。
- `SettingsService.getPermissionSummary` 请求 `/api/settings/permissions`；该路径在此前基线就不是普通默认权限。显式授权仅允许本人范围，`all=1` 仍须管理员。现有设置页未按能力隐藏此项，普通用户会见到 403 错误提示，这是历史 UI 缺口，留给 G07/G09 能力展示，不放宽后端边界。
- 创建用户、全局系统设置写入、AI 修改全局设置始终要求管理员；即使配置 `*:*` 也不能绕过 Handler/RequireAdmin 检查。
- AuthViewModel 的健康探测无 Token，原逻辑将 401 视为服务可达；该接口仍需认证，没有为探测改为公开。
- 旧 SettingsViewModel 会忽略服务器注销错误并清除本地会话。这不是后端契约变化；G07 应明确提示服务端撤销失败并保留可重试状态。

## 方法/路由快照

| 方法 | 路由模板 | 权限类别 |
|---|---|---|
| DELETE | `/api/files/:id/collaborators/:user_id` | 默认业务；自定义账号需授权 |
| DELETE | `/api/files/:id/permanent` | 默认业务；自定义账号需授权 |
| DELETE | `/api/frp/devices/:id` | 默认业务；自定义账号需授权 |
| DELETE | `/api/frp/mappings/:id` | 默认业务；自定义账号需授权 |
| DELETE | `/api/shares/:code` | 默认业务；自定义账号需授权 |
| DELETE | `/api/workspaces/:id/members/:user_id` | 默认业务；自定义账号需授权 |
| GET | `/api/ai/search` | 默认业务；自定义账号需授权 |
| GET | `/api/files` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/collaborators` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/download` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/download-zip` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/live-photo` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/preview` | 默认业务；自定义账号需授权 |
| GET | `/api/files/:id/thumbnail` | 默认业务；自定义账号需授权 |
| GET | `/api/files/recycle-bin` | 默认业务；自定义账号需授权 |
| GET | `/api/files/search` | 默认业务；自定义账号需授权 |
| GET | `/api/frp/devices` | 默认业务；自定义账号需授权 |
| GET | `/api/frp/devices/:id/mappings` | 默认业务；自定义账号需授权 |
| GET | `/api/frp/devices/:id/status` | 默认业务；自定义账号需授权 |
| GET | `/api/live-photos` | 默认业务；自定义账号需授权 |
| GET | `/api/operation-logs` | 默认业务；自定义账号需授权 |
| GET | `/api/operation-logs/export` | 默认业务；自定义账号需授权 |
| GET | `/api/resource/health` | 默认业务；自定义账号需授权 |
| GET | `/api/settings` | 默认业务；自定义账号需授权 |
| GET | `/api/settings/permissions` | 显式授权；all=1 需管理员 |
| GET | `/api/settings/rate-window` | 默认业务；自定义账号需授权 |
| GET | `/api/shares` | 默认业务；自定义账号需授权 |
| GET | `/api/storage/overview` | 默认业务；自定义账号需授权 |
| GET | `/api/workspaces` | 默认业务；自定义账号需授权 |
| GET | `/api/workspaces/:id/members` | 默认业务；自定义账号需授权 |
| POST | `/api/admin/users` | 必须管理员 |
| POST | `/api/ai/assistant/ask` | 默认业务；自定义账号需授权 |
| POST | `/api/ai/assistant/settings` | 必须管理员 |
| POST | `/api/ai/ocr` | 默认业务；自定义账号需授权 |
| POST | `/api/ai/search/nl` | 默认业务；自定义账号需授权 |
| POST | `/api/ai/summarize` | 默认业务；自定义账号需授权 |
| POST | `/api/auth/login` | 公开 |
| POST | `/api/auth/logout` | 认证后自己的会话 |
| POST | `/api/files/:id/collaborators` | 默认业务；自定义账号需授权 |
| POST | `/api/files/:id/restore` | 默认业务；自定义账号需授权 |
| POST | `/api/files/:id/share` | 默认业务；自定义账号需授权 |
| POST | `/api/files/batch-delete` | 默认业务；自定义账号需授权 |
| POST | `/api/files/copy` | 默认业务；自定义账号需授权 |
| POST | `/api/files/folders` | 默认业务；自定义账号需授权 |
| POST | `/api/files/move` | 默认业务；自定义账号需授权 |
| POST | `/api/files/upload/chunk` | 默认业务；自定义账号需授权 |
| POST | `/api/files/upload/complete` | 默认业务；自定义账号需授权 |
| POST | `/api/files/upload/init` | 默认业务；自定义账号需授权；可选 Idempotency-Key 按当前用户确认同一初始化，不能与 upload_id 并用，见 G08-MACOS-FILES |
| POST | `/api/frp/configs/save` | 默认业务；自定义账号需授权 |
| POST | `/api/frp/devices` | 默认业务；自定义账号需授权 |
| POST | `/api/frp/mappings` | 默认业务；自定义账号需授权 |
| POST | `/api/live-photos/auto-bind` | 默认业务；自定义账号需授权 |
| POST | `/api/workspaces` | 默认业务；自定义账号需授权 |
| POST | `/api/workspaces/:id/members` | 默认业务；自定义账号需授权 |
| PUT | `/api/frp/devices/:id` | 默认业务；自定义账号需授权 |
| PUT | `/api/settings` | 必须管理员 |
| PUT | `/api/settings/rate-window` | 默认业务；自定义账号需授权 |

## 验证范围

真实集成测试覆盖首页/设置常用读取接口、权限汇总的显式授权和管理员边界、登录 DTO 字段、自定义权限下查询与注销、重复登录会话隔离。文件流程仍由已有上传/下载/分享/恢复/版本测试覆盖。57 路由契约通过不能推出所有按钮业务已完成，OCR/模型效果、FRP 隧道与 iOS UI 运行不在本次结论内。iOS SDK 缺失的原构建限制保持记录。

新增 logout-all 为可选的自身会话能力，不改动冻结 iOS 57 项快照；G07 客户端需在 200 时清理会话、503 时保留重试，并正确处理重置密码后的 401。账号升级及接口语义见 [恢复指南](ACCOUNT-RECOVERY.md)。

G02 新增历史版本下载/恢复两个业务路由，见 [对象与版本报告](BLOB-VERSION-CONSISTENCY.md)。自定义路径权限仍需授权具体方法和路径/已有前缀通配符，资源读取/写入权限独立验证。版本列表新增 file_type/source_verified 及真实初始版本行；上传/复制从独立版本 1 开始。此为 G02 时点；G03 已追加完成回执复用，活动合并竞争仍可 409/Retry-After，胜者完成后重试取得相同 200。冻结的 iOS 57 条快照和登录/读取 DTO 回归继续通过，新增路由未冒充旧客户端已提供相应 UI。

G02 旧历史 source_verified 默认为 false，不能凭 file_version 关联重新打开升级前的任意 storage 引用；只有已有当前内容能力时才可读取/恢复，未证明来源的历史可能返回 403，需显示具体失败，不能伪装为空历史或恢复成功。

G02 容量概览改为当前内容、已验证保留历史和回收站的逻辑对象计量，并增加预留/可用于上传额度及未计量引用数等字段。Init/恢复/完成参数需与已持久化契约一致，旧未完成任务及已过期任务 409，配额不足 507，异常计量/配置 503。现有 Swift DTO 和三类上传入口均已发送 parent_id 及对应尺寸/分片参数；iOS 源码保持冻结，未进行 UI/SDK 验收。新增 POST upload/cancel 和完整语义见 [额度报告](STORAGE-QUOTA.md)，macOS 需区分有效预留后的可用额度和普通 remaining_bytes。

G03 完成接口保持 `item: File` 结构，新完成任务的相同 upload_id/固定 parent_id 重试返回原始 200 回执。回执不代表当前文件状态/访问权限，客户端确认 ID 后刷新列表；无需重复上传或创建新任务。旧已完成任务没有回执时仍 409，并明确说明已完成但原始结果不可恢复，不能当作过期任务自动新建重传；损坏回执 503。完成进度为 100%，uploaded_count=total_chunks，uploaded_chunks/missing_chunks 都是空列表（无需再传输），不能据空列表将已完成任务重传。冻结 iOS 未改，新 macOS 需按任务状态及文件 ID 消费结果，详见 [G03](G03-TRANSFER.md)。

G03 新任务使用不可变分片协议：仍为原 multipart 三字段再写 chunk 文件（冻结 iOS 顺序兼容），每片最高 64 MiB、每任务 16,384 片/1 TiB，并严格校验实际末片。旧未完成任务不自动认领物理分片，升级后 409，可自行取消以释放逻辑预留，字节仍保留；旧有效完成回执继续可用。请求超限 413、并发准入 429/Retry-After、读取超时 408、准入/期限支持不可用 503。新 macOS 需保留本地源并按明确状态重试，不能将取消响应当成物理磁盘已回收；参见 [分片协议与预算](STABLE-CHUNKS.md)。

G03 新临时登记协议保持 File/multipart DTO 不变；507 也可能表示服务器临时卷容量不足，409/Retry-After: 1 表示正在合并，503 表示卷/登记不可用。取消成功仅确认逻辑任务终止，登记字节异步受控回收。不要依据取消响应显示物理空间已立即释放；旧未完成任务不自动恢复，详情见 [登记协议](TRANSFER-REGISTRY.md)。

G03 速率参数名称不变，实际单位 KiB/s；仅能降低管理员上限，个人窗口也不能关闭全局高峰。空/重复/非法速率参数 400，策略配置或读取失败 503；不再静默扩大为默认速度。小于 64 的有效个人降速可用到 1 KiB/s，仍须满足分片期限。下载 200/206 后必须检查响应体完整读取，遇到中途错误可能直接断流，不会在正文中附加 JSON。GET rate-window 仍描述个人偏好，不表示全局限制已关闭。HTTP Range/条件响应及完整规则见 [速率协议](TRANSFER-RATE-POLICY.md)。

G03 空文件需明确传 total_size=0、total_chunks=0，chunk_size 可明确给正值（如 4096）。无需发空分片，直接完成原任务；总片数为 0 时仍根据 status/progress 判断是否已发布，不能省略 complete。缺少/null/负数 size 仍 400，旧非空调用不变，iOS 源码保持冻结。服务端返回真实 Content-Length: 0 文件并复用原回执；新 macOS 需实现这一路径，详见 [空文件协议](EMPTY-UPLOADS.md)。

G03 新增 POST upload/pause 与 upload/resume，必须携 expected_epoch，init/progress 新增 transfer_epoch，旧 DTO 字段不变且 iOS 冻结。新客户端需保存代次、409 后刷新状态；暂停不释放预留、不延长到期，已确认分片可继续复用。两个新方法仍需业务路径授权。详细幂等/竞态/错误/迁移规则见 [控制协议](UPLOAD-CONTROL.md)。

一旦任务 transfer_epoch>0，后续 chunk/尚未完成的 complete 须携匹配的 X-Upload-Epoch。未控制的 epoch=0 任务仍允许旧客户端省略；旧客户端不能继续一个被新客户端暂停/恢复的任务，返回 409，已完成回执确认不受此限制。新 macOS 需随控制响应更新代次并在所有数据请求中发送。

G03 下载新增强 ETag/Repr-Digest，只有精确强 If-Range 才继续旧表示；日期/弱/旧标签回退完整 200。客户端须在 200 时从零开始，206 时核对偏移/总长/标签，最终校验完整摘要，不能只凭状态或 Range 拼接。所有视频/预览/缩略图也受 download 策略；损坏/旧非 SHA-256 元数据拒绝而不自动升级，缩略图改为私有禁止存储缓存。路由和 File DTO 未变，iOS 源码冻结，新 macOS 持久化续传尚待实现；详见 [下载身份与兼容边界](DOWNLOAD-INTEGRITY.md)。

G03 ZIP 保持普通/批量内嵌/公开分享结构和下载路由，但损坏源现在拒绝整个包（完整性 409、缺失 404），不省略条目或重封坏内容。ZIP 同上传共享临时卷，507 也可能发生在打包中；活动归档超限 409/Retry-After: 1，登记不可用 503。批量下载 JSON 上限 16 KiB/超限 413，需分批选择；旧正常请求与 ZIP 命名/字节内容有回归，iOS 未改。详见 [归档协议](ARCHIVE-TRANSFERS.md)。

## G05 持久命令接口升级

现有冻结的 iOS FRP 源码未调用 deploy-config、reload 或命令接口，本批未扩展旧客户端。管理端新增 POST /api/frp/devices/:id/commands，普通默认权限允许、自定义权限账号需明确授权；资源级所有权检查仍执行。既有 deploy-config/reload 入口要求 HTTPS、有效设备注册及 32 位小写十六进制 Idempotency-Key，reload 还需 JSON 空对象。新历史列表来自 MySQL，状态和字段见 [命令协议](FRP-DURABLE-COMMANDS.md)。新 macOS 和 Agent 必须实现相应契约，不能继续用用户 JWT 执行设备命令。

2026-11-25（UTC）G09 设置扩展：原 GET /settings 和 PUT 请求保持兼容；新增 GET /settings?scope=system 仅返回允许的公开配置并标记 conditional_writes=true。新 PUT /settings 可带 expected 对象，键须准确等于本批写入项，字符串代表原值、null 代表不存在；冲突 409，无写入/成功审计。省略/null 保留旧无条件协议。GET /settings/rate-window 在原字段外新增六个系统/本人键的 expected 一致快照；PUT 可回传同集合，相关系统/本人内容改变时 409。自定义路径权限及管理员限制保持，前置客户端忽略额外响应字段；内容比较不是单调 revision。完整协议见 [原生设置](MACOS-SETTINGS.md)。

## 2026-11-27 审计游标与 CSV

`GET /api/operation-logs` 未指定 cursor_mode 时保留 page/limit/pagination 及普通 all=1 仅本人行为；新增 cursor_mode=1 返回 scope/user_id/pagination{limit,total}/cursor{snapshot_id,next_before_id,next_after_id}，普通 all=1 明确 403。before_id/after_id 互斥且须带 snapshot_id；上界仅固定新插入范围，历史保留可删除旧行。CSV 仍为原八列、保留时间格式并明确 UTC，最多 5000 行/16 MiB，添加范围/行数/截断/UTC 回执与已有下载摘要；公式样式文本加单引号，不修改数据库历史值。新原生协议用独立路径严格校验，旧客户端无需增加游标参数，真实新旧协议兼容与权限用例通过，见 [审计协议](MACOS-AUDIT.md)。

## 2026-11-27 照片分类与配对版本

`GET /api/files/search` 新可选 media_kind=image/live_photo_motion，并回显 media_kind；未指定保持旧检索，既有 file_type 与新分类取交集。照片/动态候选只含活动非目录且当前可读文件，旧空 file_type 按后缀分类，不迁移表。排序补同名ID次序，非法分类/负目录/溢出页400。Live Photo的原资源字段保留，补 current_version 供固定版本预览，并限制分页乘法溢出。旧客户端可忽略新增字段；新照片界面要求新分类回显/资源版本，不把旧服务器忽略参数当作支持。无新schema，真实旧检索/空类型/权限/绑定/迁移回归通过，见 [照片协议](MACOS-PHOTOS.md)。

## 2026-11-28 视觉失败诊断

索引状态的字段、HTTP状态和代次协议保持不变，error_code增加两个固定值：vision_output_limit表示提供方明确以length结束的未完成输出，任务终止为failed，调整模型/配置后由所有者按既有generation CAS显式重建；invalid_vision_response表示无效视觉结果，按既有次数上限退避重试。真正服务不可达仍为model_unavailable。原生将两者映射为具体说明，error_code仍为字符串；没有将推理或部分内容作为成功索引返回。手动OCR失败历史可记录vision_output_limit，其HTTP错误仍兼容原ErrVisionResponse路径。无schema变化，不改写历史任务或自动重建成功文件；详细证据与模型差异见[独立照片评估](AI-NATURAL-PHOTOS.md)。

## 2026-12-02 旧FRP执行身份收口

G10复现并停用未登记设备的用户JWT执行兼容路径：旧上报、领取、回执统一403，旧缓存不再证明在线。当前控制端管理与独立Agent租约协议保留，历史队列/配置/占用不删除或自动重放。旧客户端需要停用并注册独立身份，具体行为、真实失败/修复和升级步骤见[旧协议停用](FRP-LEGACY-RETIREMENT.md)。这不是已完成生产设备迁移或历史备份治理的声明，指定正式Review仍未读取。
