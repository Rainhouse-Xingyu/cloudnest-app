# 后端与Agent发布验收

原`scripts/release.sh`只构建后端，未包含Agent或完整性清单，复制后的部署文档还引用包外说明。G10改为薄shell入口调用标准库Python构建器，保留`make release VERSION=...`及版本参数入口；默认输出改为`dist/release/<version>/`的新目录，已有产物拒绝覆盖，不删除历史发布物。

每目标现在包含实际`cloudnest`/`cloudnest-agent`、无真实凭据的环境模板、保留相对路径的部署与docs快照、RELEASE/SOURCE元数据和SHA256SUMS。只调整包内模板的AI说明路径，使其指向同包文档。生成过程不读取或打包运行时`.env`、设备身份或用户文件，不下载模型/frpc，也不创建服务或操作数据库。

构建器使用独立目标参数与非race发布配置；macOS Agent必须由Mac以CGO构建，避免发布没有原生Keychain支持的替代实现。实际Go build info核对GOOS/GOARCH、race及CGO，归档解包后核对安全成员、完整文件清单/摘要和二进制执行权限；前后构建输入指纹一致才发布各tar包和最后的release-index。Mac默认四目标，Linux默认两个Linux目标；跨构建不冒充实际执行。支持选定目标和新输出路径，完整命令见[部署说明](../../cloudnest_go/docs/部署打包与命令行启动.md)。

Agent增加`version`/`--version`，在打开状态目录、Keychain或连接前返回构建版本、完整commit、UTC时间；多余参数拒绝。改前实际`version`退出1，改后使用包内程序验证两个版本命令及Agent多余参数拒绝，不改变设备协议版本或管理动作白名单。

## 本地实际结果

- Go1.26.11、M2/8GiB/macOS27.2.1；四目标的两个真实Go程序、实际build info、完整归档均通过。仅Darwin arm64实际执行CLI，其余三个交叉构建未执行。
- 7项真实归档/输出保护单元方法（含子用例）0.529s通过：路径穿越/绝对路径/错误根、符号及硬链接、重复成员、过量成员、摘要变化、不可执行文件、运行时环境文件、已有输出保留和错误参数拒绝。结构夹具只测试归档包络，不冒充Go业务程序；实际二进制由上述构建/解包/执行另验。
- 现有Agent命令race回归包2.525s、vet、shell/Python语法及仓库检查通过。
- **直接使用最终tar内的后端**，与固定6e2旧版真实进程在私有MySQL8.4.13/Redis/回环TLS上执行原四阶段升级和离线恢复：未迁移启动拒绝且不改结构、审核计划/执行、真实登录/文件与版本/跨用户拒绝、SQL与五项物理文件备份、损坏SQL拒绝、旧版恢复及再次升级全部通过。用例12.27s/包14.838s；新后端是非race/CGO0产物，驱动及旧版是race，不能把时间当性能对比。
- 初轮同一后端在备份阶段失败：夹具未指定独立MySQL客户端，错误为服务端目录下不存在mysqldump。仅补`CLOUDNEST_TEST_MYSQL_CLIENT_PREFIX`后重跑通过；原失败、前后同一二进制SHA及604项源码/运行时指纹一致均保留。409项Go/模块/内置迁移源码指纹还与包内SOURCE逐项匹配。

[机器账本/四目标摘要](BACKEND-RELEASE-20261202.json)、[真实升级恢复原始收据](BACKEND-RELEASE-SERVER-20261202.json)。本地包明确记录90011dd加dirty状态和源码输入摘要，不假称未提交源码已属于该commit。

892e3b5的12项CI和原始日志已全部核实通过，见[收据](BACKEND-RELEASE-CI-20261202.json)。新增Linux/Mac发布矩阵每边两个目标均核对实际归档，并实际执行Linux amd64、Darwin arm64原生CLI；其余两个目标仅交叉构建。双平台原生App归档/七类拒绝仍通过。

还下载该CI的实际Mac制品，核对GitHub制品大小/摘要、包内清单及409项Go/模块/内置迁移源码指纹，直接使用其中后端与固定6e2旧程序完成同一四阶段TLS升级/恢复：12.85s/包15.621s、SQL62405字节和五项物理清单，全部断言通过。CI构建的是GitHub合并检查提交5c0091c，关联PR head892e3b5，clean来源收据原样保留，不将它标成后续修复的程序。见[CI制品实测账本](BACKEND-CI-ARTIFACT-20261202.json)与[原始恢复收据](BACKEND-CI-ARTIFACT-SERVER-20261202.json)。发布包不含外部MySQL/Redis/Ollama/frpc/Poppler/helper；安装、生产数据和凭据、长时运行监控等范围继续按G10/G11处理。本批没有模型推理、下载、删除或生产服务变更；私有MySQL现有errmsg.sys警告未伪称消失。

SOURCE冻结的是发布输入选集，包含测试和平台专用Go文件，不是工具链的实际编译依赖清单。892e3b5的CI包共644项来源，其中409项Go/模块/内置迁移选集包含182项测试源码；逐项匹配支持来源比较，不能解释为所有这些文件均进入服务器二进制。历史机器字段名中的compiled沿用原记录，此处明确其范围。
