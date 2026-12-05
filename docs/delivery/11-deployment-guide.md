# 部署、运行与备份恢复指南

本指南依据当前G10 `a2d60ec` 的真实CLI、配置和隔离升级/恢复证据。命令供有目标环境权限的操作者审核，**本轮未对生产执行**。开发测试脚本会新建/重建测试库，只用于一次性环境，不能拿来恢复已有项目数据库。PR保持未合并，部署版本必须明确选择同一套兼容源码/制品。

## 依赖和制品

后端/Agent支持Linux与macOS的amd64/arm64；源码使用Go1.26.11。数据库为MySQL8家族、至少8.0.16，版本迁移核对InnoDB/utf8mb4/外键检查及已知定义；CI使用隔离MySQL8.0，本机实际8.4.13。Redis用于会话/限流，测试Redis7.4；Ollama与业务库独立运行，真实模型见[AI报告](06-ai-report.md)。PDF需受支持的Poppler程序目录，Linux另需原生限制工具；HEIF需单独构建并配置helper。App要求macOS26+及兼容Swift/Xcode，后端/数据库不嵌入App。

在源码仓库根目录构建并验证新输出（父目录需存在，输出目录不能已存在）：

```sh
python3 cloudnest_go/scripts/release.py graduation-demo \
  --output /absolute/new-release-directory \
  --target linux/amd64 --target linux/arm64 \
  --target darwin/amd64 --target darwin/arm64
```

发布脚本包含Server/Agent、指南/工具、来源与SHA清单，并实际解包核验；只能在宿主平台执行相应CLI，交叉构建不冒充四平台运行。固定版本/完整commit与dirty摘要应与选定源码对应。CI实际产物及包内后端旧版升级/恢复已有独立验收，见[后端发布](../remediation/BACKEND-RELEASE.md)。不要仅按文件名信任任意二进制。

## 新安装配置

由管理员预先创建独立空MySQL数据库和专用账号、Redis实例/访问权限及服务目录。迁移账号需要相应DDL/触发器/过程和完整结构可见性，普通运行账号只给运行所需权限；清理账号的元数据可见性另按临时登记/GC说明配置。不要把对测试容器授予的权限原样无审查扩到生产。

从发布包示例准备私有配置，替换所有占位值并核对文件0600、父目录保护、实际运行用户。关键项：

| 配置 | 用途/要求 |
|---|---|
| MYSQL_DSN | 明确目标，parseTime及统一时间约定；新安装loc=UTC。已有DATETIME不能直接改loc猜迁移 |
| JWT_SECRET / JWT_EXPIRE_HOURS | 独立随机≥32字节、拒绝占位；缺省168小时，非法/超限启动拒绝 |
| REDIS_ADDR/PASSWORD/DB | 会话与限流所需Redis，网络和凭据由部署方限制，不对公网开放无保护服务 |
| APP_BIND_ADDR / APP_PORT | 默认空地址绑定所有接口；按入口设计显式选监听地址和端口 |
| DATA_DIR | 独立受保护物理根；保留卷/控制元数据，不能单独删控制文件重置容量 |
| TRANSFER_TEMP_LIMIT_BYTES | 只初始化新临时卷的预算种子，缺省8GiB；既有卷用受控set-transfer-limit |
| CLOUDNEST_TLS_CERT_FILE/KEY_FILE | 同时配置绝对证书/私钥路径；客户端需信任/名称匹配，原生/Agent不跳过校验 |
| CLOUDNEST_FRP_KEY_FILE | 独立私有AES-256密钥环路径，FRP配置写入需要；不是frps token或JWT密钥 |
| AI_OLLAMA_BASE_URL / AI_*MODEL | Ollama位置；生成/OCR缺省2b-instruct、embedding0.6b，已有显式设置优先 |
| AI_PDF_BIN_DIR / IMAGE_HEIF_HELPER | 绝对原生程序目录/解码器；缺少依赖会明确失败，不伪装已索引 |
| AI_GUIDE_DOC_PATH | 为助手指定当前实际使用指南；示例历史相对路径需核对，不应指向不存在文档 |

主程序先Load当前目录.env，再Overload可执行文件旁.env；后者会覆盖已设置的进程环境。轮换JWT/修改DSN时必须核对进程实际加载来源，仅export新值可能不生效。CLI端口/数据目录参数在配置加载后覆盖对应值。不能将秘密写进命令参数、日志、聊天、仓库或公开诊断。

Ollama模型由操作者显式准备，例如 `ollama pull qwen3-embedding:0.6b` 与 `ollama pull qwen3-vl:2b-instruct`，保留实际digest和已有模型。应用启动不自动下载、删除或重建成功索引；更换Embedding/视觉包后先在独立语料评估，再按权限/CAS显式重建。8GiB主机串行推理的成功不构成所有模型/长文/并发保证。

## 正式初始化与升级

确认空库/选定目标、所有写入者已停、计划输出路径不存在且私有；从配置正确的工作目录执行：

```sh
umask 077
set -C
./cloudnest audit-schema > before-schema.json
./cloudnest plan-model-migrations > model-plan.json
```

审核目标服务器UUID/版本、数据库/账号、before结构摘要、固定动作和review_sql后，才执行：

```sh
./cloudnest apply-model-migrations < model-plan.json
./cloudnest audit-file-names
./cloudnest migrate-file-names
./cloudnest audit-storage-references
./cloudnest migrate-storage-references
./cloudnest audit-schema > after-schema.json
```

版本2计划绑定实际目标、结构和程序定义，执行前重查；输入review_sql不是任意SQL执行能力。MySQL DDL分步落地，SIGKILL后重新规划续行已知状态；没有通用自动down。版本1只读计划不能用于apply，裸migrate也不能再代替受审输入。正式初始化实测40表/310列/3物理外键，普通启动拒绝未知/缺失结构，不执行AutoMigrate。详见[模型迁移](../remediation/MODEL-MIGRATIONS.md)。

仅新空用户表运行bootstrap-admin。Bash可用不回显的read读取临时CLOUDNEST_BOOTSTRAP_PASSWORD，export后执行该命令，随即unset；要求14–72字节。不要把密码写在命令行或.env，不清空用户表重新引导。已有明文/默认账号使用[精确用户恢复CLI](../remediation/ACCOUNT-RECOVERY.md)，密码走受保护stdin，保留角色/禁用状态及文件并撤销旧会话。

升级已有库还须先保留停写一致的SQL、物理文件、配置/历史密钥及旧二进制，在独立副本按同路径演练。旧无根空间保持NULL，不自动接管个人文件；旧未验证版本/对象继续保留。旧协议实例不应连接升级后的新库并绕过认证代次、分享限制、上传epoch或设备凭据。不要无验证地回滚旧二进制读新协议数据。

## 启动、连接和日常观察

配置TLS和目录后以非特权运行用户前台启动，例如 `./cloudnest start 8443 /absolute/private-data`，或不带参数使用配置。程序在同一进程运行API、索引和临时维护worker，SIGTERM进行有界关闭；第一次仅在隔离实例确认启动和退出后再接入部署方的服务管理器。仓库未在本轮自动安装生产服务或修改防火墙。

`GET /healthz`是存活，`GET /readyz`有界核对SQL/Redis；依赖故障就绪503，不能因HTTP端口存在即判断可用。管理员 `/api/admin/metrics`给固定规模HTTP、Go运行时及SQL/Redis池状态，不能向匿名公开。API请求/SQL诊断只保留规定字段，不输出任意SQL参数/提供方错误；外部收集、保留期限与访问权限由部署方配置。

发布包的 `tools/monitor-cloudnest.py`按HTTPS只读采样，指定自建CA用--ca-file，管理员会话只从受保护--metrics-token-file读取；支持连续告警/恢复，有限轮次退出，不重启服务或向外发消息。现有验证见[运行指标](../remediation/RUNTIME-METRICS.md)。实际代理入口须配合流式响应、超时与访问边界；当前服务不信任任意转发头，登录/公开限流以实际TCP对端为准，共享NAT/反向代理会共享预算。

原生App输入相同HTTPS源，Keychain恢复后由服务器复查账户。Agent另按[FRP运行指南](../remediation/FRP-AGENT.md)准备官方frpc、独立身份/密钥及最小本地端口授权；CloudNest TLS与frps TLS分别验证。Linux用户systemd/macOS用户launchd只管理本设备Agent，不因安装App自动启用；不操作已有正式frpc/frps。

## 备份与灾后恢复

备份单元包含相同停写时点的SQL（含过程/触发器/版本账本）、DATA_DIR及卷/登记控制资料、受保护配置、FRP历史密钥环、Agent状态和对应Keychain/外部密钥引用、已验证旧二进制/版本清单。分别保管密钥和SQL密文，记录来源、时间、摘要和操作者权限；摘要检测损坏，不能证明来源可信。数据库dump工具应与目标MySQL版本兼容，实际旧8.0不支持的客户端选项失败已保留，不能照搬某台机器参数忽略错误。

先在独立新目录/库按匹配版本实际恢复并核对文件摘要、角色/显式ACL、版本、上传状态、分享/Agent及迁移账本；不把“备份文件存在”当作恢复验证。仓库已有真实旧程序→升级→SQL/五项物理清单恢复→旧版/再升级读取演练，见[空间恢复](../remediation/WORKSPACE-UPGRADE-RECOVERY.md)。仅复制运行中数据目录不证明应用一致性；网络盘/活跃卷克隆不在已验证范围。

恢复前隔离入口和FRP出站、停止所有写入及自动拉起，保存事故后资料。按可信备份恢复SQL/物理/密钥，核对模型及独立约束；开放前用实际配置来源更换JWT并使全部实例使用新值，旧会话应401。随后从可信事故后记录复核密码/禁用/角色/ACL变化；JWT轮换不能修复恢复出的旧密码/授权。

分别撤销恢复出的Agent凭据/待注册码并再认证注册，旧设备能力401；逐项撤销不应恢复的分享，旧链接404。不要以JWT轮换代替这两类能力。核实真实设备上的旧frpc和frps会话，必要的服务器token/证书轮换由有权限操作者实施，未知占用保留。缺历史解密密钥拒绝并保留密文，不生成猜测替代或直接清表。具体顺序和反例见[灾后凭据隔离](../remediation/DISASTER-RECOVERY.md)。

原生/Agent Keychain状态副本恢复已有有限实测，锁定/缺失/错误密钥不能明文回退；跨签名、跨设备、系统备份导入仍需单独验证。不要删除锁文件、vault元数据或历史目录来“修复”无法解密状态。

## 维护与验收清单

| 检查 | 放开目标环境前应取得的证据 |
|---|---|
| 配置/结构 | 实际加载来源、无占位秘密、匹配版本、受审计划/结构及独立约束 |
| 数据/权限 | 真实上传/下载SHA、版本、跨用户拒绝、空间角色和分享限制 |
| AI | 实际模型/digest/依赖、成功索引及失败诊断、固定语料评估，不只健康端口 |
| FRP | 独立Agent/CA/token、三层注册及目标nonce、冲突/停止/清除/重启语义 |
| 观察/恢复 | 就绪依赖故障、受保护指标、告警/恢复、可用的匹配备份及真实还原 |
| 客户端/制品 | Universal/签名/清单、真实安装位置启动、会话/传输兼容；正式发行身份另验证 |

GC、过期租约、临时对象对账、容量修改和历史时间转换均有专门受控维护命令，不在日常启动时猜测清理。先执行只读audit并遵循[GC](../remediation/STORAGE-GC.md)、[临时登记](../remediation/TRANSFER-REGISTRY.md)、[时间迁移](../remediation/MYSQL-TIMESTAMPS.md)；未知/blocked保持保留和收费，不能把测试脚本或删除历史当作生产治理。

G10真实验收入口见[阶段核对](../remediation/G10-ACCEPTANCE.md)。本文给出可复核流程，不证明操作者的生产部署、外部日志平台、公证/正式签名、长期运行、跨实例/多卷/断电或所有规模已验收。目标环境的凭据/破坏性步骤需其操作者审核执行，本任务没有代为实施。
