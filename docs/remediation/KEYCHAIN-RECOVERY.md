# Agent 加密状态副本与钥匙串恢复边界

2026-12-02 的原生专项使用 macOS Security API 创建独立临时钥匙串，生成真实 vault 密钥并加密身份和运行日志。复制 `vault.json`、`identity.json`、`state.json` 到另一私有目录后，由新测试进程重新获取钥匙串密钥并读取，避免父进程保留的 AEAD 使测试假通过。没有读取或修改登录钥匙串、默认钥匙串或搜索列表。

## 实测结果

| 恢复状态 | 结果 |
| --- | --- |
| 加密状态和原元数据副本，原临时钥匙串可用 | 新进程读出两个合成内容，磁盘密文/元数据未改写 |
| 原钥匙串锁定 | 新进程返回 ErrVault；显式解锁后同一副本可读 |
| 副本元数据引用独立钥匙串，缺少原 account | 新进程返回 ErrVault，没有自动替换密钥 |
| 同 account 被配上不同密钥 | AES-GCM 认证拒绝，不返回明文 |
| 已加密副本缺少 vault 元数据 | protect-state 返回 ErrPlainState，不生成新 vault；恢复保留的原元数据后可读 |

单项 7.36s、包10.790s（race）通过；随后现有钥匙串创建/锁定及真实 protect-state CLI 与新测试三项全部通过，零跳过，包13.770s。598项源码/运行时指纹一致，[机器验证账本](KEYCHAIN-RECOVERY-20261202.json)记录日志与源码SHA。现有 CI 的 `^TestDarwinKeychain` 自动包含新用例，新提交结果独立核实；父提交1279595不包含此测试。

## 操作含义与限制

Agent 状态备份只包含密文和密钥引用。缺少原密钥时不能靠新建同名钥匙串、重新运行 protect-state 或改 vault.json 恢复原明文。保持原副本并通过目标环境认可的钥匙串恢复流程处理；无法取回密钥时，核验设备和所有者后按[灾后凭据恢复](DISASTER-RECOVERY.md)撤销旧身份并重新注册，保留旧状态/审计资料，不覆盖历史记录。

本次原钥匙串一直保留，仅复制状态文件；没有导出/导入钥匙串、迁移到另一设备/用户、变更正式签名身份，也没有证明系统备份或 iCloud 钥匙串可恢复本实现的密钥。成功解密旧本地身份不代表服务器仍应接受它；服务端撤销和 SQL 回退隔离由独立恢复演练验证。运行中隧道和 FRPS token/证书另行处理。

复现：在 macOS 的 Go 环境启用 CGO，执行 `go test -tags=keychainnative -race -count=1 -v ./internal/frpagent -run '^TestDarwinKeychain'`（目录 `cloudnest_go`）。测试只清理自己创建的临时钥匙串和临时目录，不处理现有用户数据。
