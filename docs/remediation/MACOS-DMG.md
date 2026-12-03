# macOS 安装镜像与复制验收

G10 的分发子项。现有 ZIP 的双架构/严格签名/解包清单验证保留；新增原生只读 DMG，包含 `CloudNest.app`、指向 `/Applications` 的快捷方式及安装说明。此项不启动正式应用、不访问会话钥匙串、不替换用户已有应用或数据。

## 构建与制品

先按 [macOS 构建说明](../../cloudnest_macos/README.md)产生 Universal Release，再运行：

```sh
python3 scripts/package-macos-dmg.py \
  /path/to/Build/Products/Release/CloudNest.app \
  /path/to/new-output-directory
```

输出目录的父目录必须已存在，输出目录自身必须不存在。只有退出0且同时存在 `CloudNest.dmg` 与 `CloudNest-dmg.json` 才构成完成；失败/中断可能留下 `.incomplete.dmg` 或无收据镜像，不当作验收成功。已有输出拒绝覆盖，顶层 App 符号链接和 App 内的输出路径在创建目录前拒绝。

构建器复用 ZIP 构建器的正式 bundle ID、实际执行权限、arm64/x86_64 和严格 codesign 校验。用系统 ditto 复制到私有 staging，核对整个 bundle 的路径/类型/权限/大小/摘要/链接目标；用 hdiutil 创建 HFS+ UDZO 镜像，再执行真实镜像 checksum 验证。只读挂载到私有临时目录后，确认只读文件系统标志，重新核对 App 签名和完整清单、Applications 链接目标及安装说明；再从挂载卷复制 App 到另一个私有 Applications 目录，重复上述核对。

所有已知挂载设备按本次创建的镜像精确路径核对后卸载，包括 attach 已创建块设备但尚无 mount-point 的情况。卸载失败保留私有工作目录供检查，不强制卸载、不递归清理仍挂载的文件系统。没有清理其他镜像或磁盘。挂载使用 nobrowse/noautoopen，不打开 Finder 或运行 App。

收据包含实际版本/最低系统、架构、可执行文件及 bundle 清单摘要、镜像大小/摘要、挂载与复制结果。`packaging_checkout_*` 只说明打包时 checkout，不证明任意输入二进制的构建来源。本机使用数量配额批次已经实际构建的 Universal Release；此后 `c00f291..2b7423b` 没有 App/Core 源码差异，仍明确保留原构建日志及该包的可执行文件摘要。新 CI 将直接使用同一 run 刚构建的 App，不借用本机旧二进制。

## 安装、更新与首次运行

1. 从可信发行位置取得 DMG 和收据，以 `shasum -a 256 CloudNest.dmg` 核对记录的镜像摘要，再打开镜像。
2. 将 CloudNest.app 拖到 Applications；没有系统目录写权限时，复制到自己的 `~/Applications`。这是无服务、无特权安装的 App bundle。
3. 更新前退出已运行的 CloudNest。先保留旧版 App，再处理同名替换；不要在仍运行时覆盖 bundle，也不要同时混用两个版本操作同一传输检查点。
4. 只替换 App，不清除 Keychain、Application Support、传输记录、服务器数据库或文件。版本降级不能假定可读取新版检查点，应先核对对应版本的兼容说明。
5. 从安装位置启动。首次钥匙串访问只对确认来源/签名的 CloudNest 构建授权；拒绝或系统锁定时保留原会话数据，使用应用的明确错误与重试。后端连接、账号和TLS证书按[服务器连接说明](G07-MACOS-FOUNDATION.md)配置。

本地自动验收仅复制到私有临时 Applications 目录并验证，随后正常卸载和清理；没有宣称在真实 `/Applications` 覆盖旧版、跨签名钥匙串升级或首次 GUI 启动通过。既有私有 GUI/传输验收来自各专题，不能当作本次正式入口启动证据。

## 实际验证与发行边界

本机 M2/8GiB、macOS27.2.1 的实际镜像通过原生 checksum、只读挂载、严格签名/双架构和复制一致性。五项额外真实检查通过：已有输出字节不变、App 内输出拒绝、App 符号链接拒绝、翻转镜像字节后在挂载前被系统 checksum 拒绝，以及仅附加未挂载设备的正常卸载。没有替换系统工具输出或使用假签名。

首轮实际失败保留：将 hdiutil stderr 合入 stdout 后，macOS27 的弃用警告污染 plist，产生 `ExpatError: junk after document element`。该次没有完成收据且镜像已经卸载。现在 stdout/stderr 分离，警告仍保留，严格解析机器输出；原镜像复测的独立 stdout 是有效 plist。macOS26/27 CI 都接入同一真实镜像/五项检查，结果按新提交另核对，见[机器账本](MACOS-DMG-20261203.json)。

当前 App 是 ad-hoc 本地/CI 构建；镜像 checksum、codesign 完整性及复制成功不构成 Developer ID、Gatekeeper 接受或 Apple 公证证据。Apple 的[打包指南](https://developer.apple.com/documentation/xcode/packaging-mac-software-for-distribution)区分容器与分发签名，[公证指南](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)要求适用的分发签名与公证流程。没有关闭系统安全策略、移除下载隔离属性、上传公证服务或请求个人密码/私钥。本批不冒充已公证的对外发行版；需要正式发行身份的步骤留作有凭据的发行流程。Go 后端/Agent及外部数据库、模型、frpc等依赖不嵌入 App 镜像。
