# FRP功能设计与测试报告

CloudNest管理设备、服务器身份、映射、加密配置版本及白名单命令，设备Agent集成官方frpc建立真实隧道。功能基准G10 `a2d60ec`；公网历史验收与当前源码的隔离原生测试分别说明，不把保存配置、进程启动或一次手工连通等同于完整闭环。

## 管理平面和数据平面

用户以CloudNest会话管理自己设备/服务器/映射，敏感注册码签发和撤销要求再认证。一次注册码仅短期使用，兑换为独立设备凭据；服务端保存摘要、所有者和身份代次，轮换/撤销围栏旧代次。用户JWT不能冒充Agent执行领取/回执；三个旧JWT设备执行接口已统一403并保留历史数据。

服务器登记明确地址、端口、TLS身份及不可变revision，FRP token和配置密文用密钥环保护。编辑服务器或映射不会回写历史版本。生成、预览、保存、部署和回滚是不同动作：回滚追加新历史，不倒改旧记录；生成成功仍未建立隧道。

Agent只接受HTTPS控制origin，CloudNest CA与frps CA分别验证，禁止重定向和任意环境代理。官方frpc固定0.71.1四平台二进制摘要，校验版本文本不能代替摘要。配置严格白名单解析并重编码，限制指定frps地址/端口、字面量回环上游及本地允许端口；拒绝模板/includes/plugins/visitors/任意shell等。调用固定frpc verify，再由固定程序/参数启动。当前开放TCP/HTTP/HTTPS；STCP/XTCP按实际需求另评估，未冒称实现。

数据实际流向为外部访问者→frps→frpc→本地上游，不经过Go文件API。CloudNest注册请求、frpc控制注册、代理资源注册和最终应用响应是四层独立证据；TLS CA/token成功也不能证明Host/SNI或上游配置正确。

## 持久命令与进程恢复

命令包含request_id、动作、固定配置身份、期限和领取/执行租约。Agent先落claim意图，执行前续租，再持久结果后回执；同命令重领重发已保存结果，不重复执行已完成动作。外部副作用有不确定窗口，协议允许受控重试，不宣称“恰好一次”。结果、心跳及诊断只允许固定枚举/有界字段，不回传原始frpc日志或token。

| 动作 | 持久/运行含义 |
|---|---|
| deploy_config | 保存经过验证的恢复配置并启动frpc |
| start | 启动已保存配置；缺配置则拒绝 |
| stop | 停止受管进程，保留恢复配置与运行资源占用 |
| reload | 停止再按当前配置启动，会短暂中断 |
| diagnose | 核对官方frpc注册状态，全部预期映射注册才诊断ok；不代替端到端nonce响应 |
| forget_config | 停止并持久清除恢复意图；服务端首次有效成功回执释放对应身份代次运行占用 |

映射记录和运行占用账本分离；部署可能运行后预留资源。stop、超时、失败、删除映射资料、旧重复回执均不能自动释放不确定端口。服务器作用域/资源键与数据库锁防并发冲突，未知/离线占用保留待核验。退役也保留配置历史及未知运行状态，不抢占现有服务。

本地状态0700/0600、受控FD/原子落盘/锁及AES-GCM保护；macOS默认Keychain，Linux需状态目录外私有32字节密钥，无明文失败回退。frpc token通过继承匿名管道供给，避免参数/环境泄漏。监督进程持有精确子进程句柄和继承锁；Agent SIGKILL关闭存活管道后监督进程回收frpc，可从保存意图恢复。监督进程也被强杀时拒绝假定残留已消失，不依据旧PID文件或killall接管。

launchd用户会话和systemd用户服务提供自动重启。短时控制端停机不主动切断已有隧道，恢复后处理持久命令；重新启动Agent先认证，明确凭据撤销则停止并退出。细节与命令见[Agent运行指南](../remediation/FRP-AGENT.md)、[占用协议](../remediation/FRP-RUNTIME-RESERVATIONS.md)。

## 当前源码的原生隔离验收

最新a2d60ec的精确CI含Linux原生/systemd、macOS实际Keychain、两平台Agent发布和实际TCP/HTTP/HTTPS访问，见[G10收据](../remediation/MACOS-DMG-CI-20261204.json)。测试采用真实编译Agent CLI、固定官方frpc/frps、私有TLS后端、一次性MySQL/Redis及随机上游字节；不是伪造进程状态或只检查配置文件存在。

| 场景 | 验收要点 |
|---|---|
| 注册/命令闭环 | 一次码兑换、独立认证、领取/续租/固定配置/持久结果/回执，错身份和租约拒绝 |
| 三种隧道 | 实际TCP字节、HTTP Host、HTTPS SNI到随机本地上游，逐映射注册数正确 |
| 启停/重启/断线 | stop/start/reload、Agent正常退出恢复、frps断线重连及控制端停机恢复 |
| 强制终止/服务监督 | Agent SIGKILL后frpc回收、锁释放/恢复；监督双故障拒绝、systemd重启恢复 |
| 撤销/退役/清除 | 运行中撤销停止进程；forget持久清除后重启start/reload拒绝；正确代次回执才释放占用 |
| 安全边界 | 恶意配置、错误CA/重定向、假冒二进制、状态路径/权限/密钥拒绝，原始秘密不入日志 |
| 历史升级 | 真实旧版50ac→新程序保留凭据/配置密文/安全命令，取消旧激活租约并对账，不重放旧Redis队列 |

G09还通过原生窗口创建/编辑服务器、设备、映射、配置预览/保存/历史部署和真实三隧道操作，见[原生FRP](../remediation/MACOS-FRP.md)及相应GUI专题。GUI点击与实际注册/数据探测分别记录，不能只根据“命令成功”文本判定可达。

## 公网129.146.81.189的历史测试

操作者准备的Ubuntu24.04 x86独立frps，控制17000、HTTP18080、HTTPS18443、TCP20080；保留正式服务及其他frpc。测试证书七天有效，CA/token安全复制，server.key留在服务器。公网测试用实际管理API下发给Agent，三条代理各返回随机nonce，停止后nonce消失同时控制TLS仍可认证，排除整台服务器断网造成的假停止。

2026-11-13源提交 `f83e4b641ddee819596b49266a1ade4e92016f7a`，北京时间19:42:30启动的完整复测通过，用例87.60s/包90.382s；三映射、启停、Agent重启、持久forget及再部署/再清除均执行。HTTP使用公网IP Host，HTTPS使用example.com SNI；不依赖公共DNS或接受外部网页作为成功。原始记录见[独立公网验收](../remediation/FRP-PUBLIC-ACCEPTANCE.md)。

早期北京时间10:33 Agent原文 `public command diagnose: failed/diagnostic_failed, want ok`；服务器UTC02:33:51.738记录 `new proxy [device_1_map_1] type [tcp] error: port already used`。用户手工frpc0.71.0与Agent官方0.71.1均指向129.146.81.189:17000，信任同CA并读同token；手工只注册TCP20080、在服务器回环curl，Agent另有管理API/持久命令/三代理注册和Mac公网探测。失败在代理资源占用层，不是已证明控制地址、CA/token错误。释放手工测试端口后上述完整测试通过，未停止正式服务或抢占监听。

当时example.com纯HTTP Host曾超时，而同端口IP Host及HTTPS SNI可达；原因未确认，换Host的通过没有被称为域名HTTP路径修复。TUN/透明代理可能先接受本机TCP，裸Dial不能证明远端监听；操作者对测试IP设置DIRECT后仍以真实nonce响应为准。

这套旧七天证书如今不能作为可用测试凭据。后续公网复测必须由操作者更新独立实例证书/凭据和授权端口；不能把过期误当公网不通，也不自动修改服务器防火墙或正式服务。本轮没有新的公网测试，当前a2d60ec的三隧道证据来自上述隔离原生CI，不倒写为旧公网实例最新验收。

## 复现与限制

本地/CI入口scripts/test-agent-native.sh，Linux加--systemd；公网由操作者先按scripts/prepare-public-frps-test.sh准备独立实例，再运行scripts/test-agent-public.sh，证书/token仅通过私有文件。每次使用新身份、临时目录、随机上游与明确端口，不用已有业务映射做破坏性验证。

本报告不证明长期离线/系统休眠、掉电、多主机未知残留的自动安全接管、跨签名/跨设备Keychain迁移、任意域名DNS或所有透明代理规则。监督双故障、旧缓存/备份密钥和离线占用仍需操作者按证据处理；发布ad-hoc及本机通过不等于所有部署环境。STCP/XTCP、无限远程shell和所有者之外的服务控制没有被本项目作为已完成能力提供。
