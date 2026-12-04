# 系统总体架构

CloudNest由原生macOS客户端、Go分层单体服务、MySQL、Redis、物理文件目录、Ollama及独立FRP Agent组成。业务库保留MySQL，没有拆成微服务或迁移到新的业务数据库。以下图描述当前代码，未把规划中的Finder File Provider、对象存储服务、ANN集群或任意远程shell画成已实现组件。

![CloudNest系统总体架构](assets/architecture.svg)

## 进程、分层与依赖

服务入口为 `cloudnest_go/cmd/server`。入口先校验配置与数据库版本，构造 `internal/app.Container`，注册Gin路由，并在同一服务进程启动AI索引worker和临时对象维护worker。SIGTERM/Interrupt取消共同生命周期，HTTP进行有界关闭并等待worker退出。维护子命令先分流，不通过正常HTTP服务冒充迁移执行。

HTTP层依次承担路由化日志/指标、panic和传输中断处理、读取保护、身份/路径策略等职责。Handler处理有界输入和HTTP契约，Service组织业务策略，MySQL Repository在事务内核对资源、版本、权限及审计。`internal/service/contract` 定义共享业务错误与协议结构，避免将内部SQL错误原文作为用户错误。复杂文件、FRP命令、索引和物理对象机制分别有独立包，并非每个HTTP接口都直接访问所有依赖。

MySQL保存账户、逻辑目录、版本、授权、上传和临时登记、AI索引任务/块、Agent命令/租约、运行资源占用及审计。Redis用于用户会话登记和限流；旧FRP Redis LPop执行路径已停用，可靠命令和索引意图在MySQL持久化。服务连接数据库不会自动执行ORM结构重建，正式升级通过受审计划及版本账本。

macOS工程位于 `cloudnest_macos`：App中的SwiftUI/AppKit视图组合原生窗口与交互；Core提供ServerAPI、SessionState、TransferManager、FRPCommandManager及各业务状态/协议。Token放入Keychain，用户偏好与Token分开。传输检查点和FRP命令意图绑定服务器/账户，不把一个窗口的旧选择或另一个账户的回执用于当前操作。原iOS工程保留为历史参考，本轮未增加iOS功能。

## 三条重要执行链

文件上传先建立带身份、目标、大小、分片约定和期限的持久任务；分片写入私有候选后确认，完成阶段验证对象并在事务中发布逻辑文件、版本、容量和审计/索引意图。物理内容以SHA-256标识，逻辑文件与物理对象分离。读取租约保留正在消费的对象，但不能替代文件资源授权。下载通过同一校验FD、强ETag和完整表示摘要支持可靠Range恢复。

AI索引由上传/版本/复制等业务事务创建或更新持久意图。worker在事务外提取、OCR/视觉分析、切块和调用独立Embedding；提交时重新核对源hash和代次。检索在当前权限下组合关键词与向量精确扫描，融合排序，返回前再核对源/授权。它不是“让LLM输出SQL再LIKE”，也不把完整向量扫描称为HNSW或其他ANN。

FRP管理API与隧道数据面分开。设备使用独立凭据主动领取持久命令，Agent核验白名单动作/配置版本，通过官方frpc建立连接并记录结果再ACK。官方frps转发到映射上游；Go后端不重新实现FRP协议，也不将用户JWT作为设备执行身份。心跳、命令租约、配置/服务器版本及资源占用共同限制离线、重试和清除后的行为。

## 信任与部署边界

macOS连接使用受验证的HTTPS来源；匿名分享接收使用独立会话，先确认来源再发送提取码，不向分享服务器附带账户Token。Agent凭据、FRP服务器秘密与用户会话是不同身份域。FRP配置资料用版本化密钥保护，诊断只返回允许的固定字段；子进程按被监督的句柄管理，不能通过持久PID文件随意接管或killall。

Ollama、Poppler/HEIF helper、frps/frpc及数据库是实际外部依赖。包里没有伪造这些服务的成功响应。原生解析、图像准备、模型调用、检索扫描、传输临时卷与对象校验分别有预算；进程内准入不能推导为全机或跨实例硬限额。当前部署可用于单体毕业设计场景；冷盘、多卷、断电、百万级向量和跨实例公平性仍须按各自范围验证。

实现依据：`internal/app/container.go`、`cmd/server/main.go`、`internal/middleware/auth.go`、`internal/indexqueue`、`internal/blob`、`internal/transfer`、`internal/agentcommand`、`internal/frpagent`及原生App/Core。最新G10源码和CI来源见[阶段验收](../remediation/G10-ACCEPTANCE.md)，最终API/功能/测试材料另按交付清单完成。
