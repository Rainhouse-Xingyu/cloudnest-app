# CloudNest for macOS

CloudNest 使用 SwiftUI 原生分栏、窗口、工具栏和设置场景，跟随系统外观。G07 提供登录、会话恢复和退出、账户信息及服务器状态，G08 接入文件和传输。G09 已接入 AI 检索、FRP 设备/服务器/配置和命令；映射编辑已接入，注册/撤销已接入，协作等扩展继续实施。

## 构建与测试

应用部署目标为 macOS 26.0，Swift Package 测试要求 Swift 6.2 或更新版本。在仓库根目录运行以下命令，或在 Xcode 中打开 `cloudnest_macos/CloudNest.xcodeproj` 并选择 CloudNest scheme。

```sh
CLOUDNEST_TEST_KEYCHAIN=1 swift test --package-path cloudnest_macos
xcodebuild -project cloudnest_macos/CloudNest.xcodeproj -scheme CloudNest \
  -configuration Release -destination 'generic/platform=macOS' build
```

设置 `CLOUDNEST_TEST_KEYCHAIN=1` 会用随机服务名对登录 Keychain 做一轮写入、更新、读取和删除。GitHub Actions 分别在 macOS 26 和 Xcode 27 runner 构建并执行测试。工程使用临时签名，供本机和 CI 验证。

## 打包复核

Universal Release构建后，在仓库根目录运行`python3 scripts/package-macos-app.py /path/to/CloudNest.app /path/to/new-output-directory`。脚本先验证发布版ID/双架构/签名，再归档、解包并核对内容，输出ZIP及摘要清单。CI还执行七类真实损坏/错误产物拒绝检查，方法和来源边界见[macOS发布包复核](../docs/remediation/MACOS-PACKAGING.md)。工程目前仍用ad-hoc签名，打包成功不表示已完成Apple公证或最终安装验收。

## 连接后端

普通下载采用连续 Range 响应，在有背压的磁盘块边界记录恢复检查点，重新打开应用后仍核对前缀和强 ETag。独立 opt-in GiB 测试、实际窗口恢复和内存测量方法见 [原生大文件验收](../docs/remediation/MACOS-LARGE-FILES.md)。

打开应用，输入 CloudNest API 的 HTTPS 源地址，例如 `https://cloudnest.example:8443`，以及现有账户的用户名和密码。服务证书需要受 macOS 信任，证书名称需要匹配该地址。服务应将该源下的 `/api/auth/login`、`/api/auth/me`、`/api/auth/logout` 和 `/api/resource/health` 路由到 Go 后端。

登录后，应用将会话保存在 Keychain，在恢复会话时向服务查询账户状态。服务器状态单独检查资源权限，自定义权限账户仍可恢复会话和退出。服务器不可达时可在窗口工具栏重试，或按 Command-R。重新登录时可输入另一台服务器。

文件页提供版本历史、所选历史版本下载、确认后追加恢复，以及选择本地文件上传为新版本。上传捕获确认基线，冲突后需取消并重新确认，不覆盖未见的新版本。传输页分别显示已确认进度、最近五秒速度及校验/发布阶段，暂停或重新开始时重置速度。协议和验证边界见 [G08](../docs/remediation/G08-MACOS-FILES.md)、[版本上传](../docs/remediation/VERSION-UPLOADS.md)、[历史版本](../docs/remediation/MACOS-VERSIONS.md) 和 [速度](../docs/remediation/MACOS-TRANSFER-SPEED.md)。

AI 页支持真实自然语言检索、原文片段、来源、索引状态与确认后重建；远程连接页支持设备/映射/配置历史/运行状态、五种命令确认和持久原请求重试。入队回执与 Agent 执行成功分别显示，应用重开不会自动重放远程操作。边界和验收见 [G09](../docs/remediation/G09-MACOS-EXTENSIONS.md) 与[命令恢复](../docs/remediation/MACOS-FRP-COMMANDS.md)。设备/映射编辑已接入；注册/撤销已接入；协作、分享和扩展设置继续实施。

服务器分段已接入[登记与编辑](../docs/remediation/MACOS-FRP-SERVERS.md)、每页 50 项、版本冲突核对和保留/替换/清除 token。服务资料保存、Agent 部署和正在运行的隧道分别处理；设备/映射编辑已接入；注册/撤销已接入，其余扩展继续实施。

配置历史支持[脱敏预览、生成保存与历史复制](../docs/remediation/MACOS-FRP-CONFIGS.md)。保存/历史追加先确认，成功后仍须在历史中另行确认部署；实际 Agent 三隧道与停止已有独立 GUI 验证，配置追加故障恢复的剩余边界见协议。

设备支持[添加、内容基线编辑、显式清空地址、退役及保留详情](../docs/remediation/MACOS-FRP-DEVICES.md)。退役保留历史/占用，不表示离线隧道已停止；新客户端遇到内容冲突需刷新重新核对，旧客户端调用保持兼容。

映射支持[添加、内容基线编辑和确认移除](../docs/remediation/MACOS-FRP-MAPPINGS.md)，区分服务器作用域与旧全局记录的端口语义。映射资料变更不自动部署，运行采样显示配置 ID；实际三隧道、并发编辑冲突、移除资料后保留运行及分别停止已通过独立 GUI 验证。

设备操作支持[Agent 注册码与凭据撤销](../docs/remediation/MACOS-FRP-ENROLLMENT.md)，要求当前密码和设备确认，区分密码验证失败与用户会话失效。一次码仅在窗口内保留、遮罩显示并显式复制；实际 Agent CLI 兑换/心跳及原生撤销已验证，目标 Agent 安装/启动仍按 CLI 文档执行。

[协作空间](../docs/remediation/MACOS-WORKSPACES.md)支持确认创建、成员添加/角色改派/移除及独立根目录文件管理。查看者只读，写入仍由服务器鉴权；旧空根空间不回退个人目录。成员编辑核对已读角色，新邀请不会覆盖已有成员；文件沿用现有传输队列，个人复制可选可写空间，空间内移动/复制不提供出空间目标。角色刷新和成员撤销后的列表清理已有实际窗口验证。

个人文件支持[单文件协作者](../docs/remediation/MACOS-FILE-COLLABORATORS.md)：所有者按用户名添加只读/读写授权，核对当前权限后调整或撤销；读取者仅可查看。新邀请不覆盖已有授权，旧窗口冲突后需关闭刷新。空间文件继续使用空间成员角色，缺失所有者资料时不推定管理权；授权撤销后的名单和文件清理已有实际双账户窗口验证。

[分享管理](../docs/remediation/MACOS-SHARES.md)支持文件入口和侧栏列表、确认创建、有效期、可选提取码、下载次数上限、显式复制链接及确认撤销。文件名按当前读取权限显示，提取码不写入链接或持久状态；未知创建回执须先刷新核对。原生创建/管理与独立匿名访问协议已验收，接收链接的原生打开和匿名流式下载继续实施。


安装镜像：`python3 scripts/package-macos-dmg.py /path/to/CloudNest.app /path/to/new-output-directory` 在仓库根目录执行，输出只读DMG及摘要收据。`scripts/test-macos-dmg.py` 额外核验五项拒绝/设备清理，CI两平台实际执行。镜像含Applications快捷方式及安装说明；构建器实际只复制到私有测试目录，不替换用户旧版或访问钥匙串。当前ad-hoc构建未公证，完整流程及边界见[安装镜像说明](../docs/remediation/MACOS-DMG.md)。
