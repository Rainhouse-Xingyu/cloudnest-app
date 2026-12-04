# 数据库设计与 ER

本设计以正式初始化的实际结构为准。对新的受守卫MySQL8.4.13空库，执行版本二模型计划/执行、文件名迁移及存储引用迁移，并通过模型/认证/文件/Agent结构检查，得到 **40表、310列、107个不同索引、3物理外键、5触发器、1存储过程**。注册111条Gin路由前后的结构指纹不变。没有调用参考AutoMigrate，也没有读取或修改真实项目数据。

冻结基线的38张业务表只是其中一部分；`cloudnest_model_migration`和`cloudnest_schema_migration`是正式执行后新增的两个账本。[完整数据字典](DATABASE-DICTIONARY.md)列出全部字段/类型/可空性/附加属性与索引，[机器清单](data/database-catalog.json)保留规范化结构和来源摘要。原始审计140条索引元数据行表示多列索引的分量，不是140个不同索引。

## 数据域和职责

| 数据域 | 表 |
|---|---|
| 身份与路径策略 | user、role、user_role、user_path_permission |
| 逻辑文件与协作 | file、file_namespace、file_permission、file_version、workspace、workspace_user |
| 对象保留与配额 | storage、storage_read_lease、storage_garbage、storage_quota_policy、user_storage_ledger |
| 上传与临时卷 | upload_task、upload_chunk、transfer_volume、transfer_artifact |
| 分享与媒体 | share、live_photo |
| AI | ai_metadata、ai_task、ai_index_job、ai_index_document、ai_index_chunk |
| 设备身份/命令 | device、agent_binding、agent_command |
| FRP配置与运行占用 | frp_server、frp_server_revision、frp_mapping、frp_mapping_pool、frp_config、frp_reservation、frp_reservation_schema |
| 运维与结构 | operation_log、system_setting、cloudnest_model_migration、cloudnest_schema_migration |

## 实际物理 ER

![三条实际外键](assets/storage-foreign-keys.svg)

`file.storage_id`、`file_version.storage_id`和`storage_read_lease.storage_id`均引用`storage.id`，UPDATE和DELETE均为RESTRICT。文件夹/尚无内容的逻辑节点允许当前storage_id为空；版本和读取租约要求非空。没有把其他业务关联画成数据库已经强制的外键，也没有假定管理员天然能读取所有存储对象。

## 逻辑 ER 与历史兼容

下列ER按关联字段描述数据关系，**虚线表示逻辑关联，并非已落地的数据库外键**。历史删除/未核验引用可能没有当前目标，因此目标端保守表示0或1；新写入仍须遵循Repository的更严格授权和存在性检查。全量字段、物理索引和三条实际外键以数据字典为准。

### 身份、目录与协作

```mermaid
erDiagram
    USER o|..o{ USER_ROLE : user_id
    ROLE o|..o{ USER_ROLE : role_id
    USER o|..o{ USER_PATH_PERMISSION : user_id
    USER o|..o{ FILE : user_id
    FILE o|..o{ FILE : parent_id
    USER o|..o{ WORKSPACE : owner_id
    FILE o|..o| WORKSPACE : root_file_id
    WORKSPACE o|..o{ FILE : workspace_id
    WORKSPACE o|..o{ WORKSPACE_USER : workspace_id
    USER o|..o{ WORKSPACE_USER : user_id
    FILE o|..o{ FILE_PERMISSION : file_id
    USER o|..o{ FILE_PERMISSION : user_id
    FILE o|..o{ FILE_VERSION : file_id
    USER o|..o{ FILE_VERSION : create_user
```

`file`把用户目录树与物理对象分开。活动名称唯一索引以用户及生成的父范围/名称键约束，避免根目录跨用户冲突和NULL父目录绕过；回收状态参与活动键，不等于回收记录不计容量/数量。移动、复制和递归删除仍需范围锁、重读及每个后代授权，唯一索引不能代替业务权限。

新空间有真实根文件，成员角色对根内资源生效；旧无根空间不会自动接管原私有文件。单文件授权与空间成员关系是不同来源。版本以(file_id,version)唯一标识；`source_verified`区分已核验新版本和不能随意信任的旧引用。未经授权的storage_id不能凭调用版本API变成可读内容。

### 对象、上传、分享与媒体

```mermaid
erDiagram
    USER o|..o| USER_STORAGE_LEDGER : user_id
    USER o|..o{ UPLOAD_TASK : user_id
    USER o|..o{ UPLOAD_TASK : quota_user_id
    UPLOAD_TASK o|..o{ UPLOAD_CHUNK : upload_id_to_numeric_id
    UPLOAD_TASK o|..o{ TRANSFER_ARTIFACT : task_id
    TRANSFER_VOLUME o|..o{ TRANSFER_ARTIFACT : volume_id
    TRANSFER_ARTIFACT o|..o{ UPLOAD_CHUNK : artifact_token
    STORAGE o|..o{ STORAGE_GARBAGE : storage_id
    FILE o|..o{ SHARE : file_id
    USER o|..o{ SHARE : user_id
    FILE o|..o| LIVE_PHOTO : image_file_id
    FILE o|..o| LIVE_PHOTO : video_file_id
```

上图不重复三条物理外键。`upload_chunk.upload_id`是指向上传任务数字主键的内部关联，不应与API返回的字符串`upload_id`混淆。`transfer_artifact`保存候选、归档或缓存的卷/路径、文件身份、摘要、状态与期限，回收只信任登记并核对的对象。未知旧文件不因没有SQL引用就自动删除。

用户账本保存逻辑已用与预留、计量有效性和revision。版本上传可由协作者发起，任务保存文件所有者作为quota_user_id；新的数量策略同时核验相关用户，不只收费发起人。`storage_quota_policy`是策略锁锚点，实际配置值在system_setting中；`file_namespace`也参与排序范围锁，二者不是业务对象外键表。

分享保存提取码哈希和访问限制，下载次数在实际准入时事务核对；元数据详情、拒绝和条件无正文响应不应被当作已成功下载。Live Photo保存图片/视频配对，查看和播放需要两源读取权，修改需要相应写权，不以配对记录替代授权。

### AI索引

```mermaid
erDiagram
    FILE o|..o| AI_INDEX_JOB : file_id
    FILE o|..o| AI_INDEX_DOCUMENT : file_id
    AI_INDEX_DOCUMENT o|..o{ AI_INDEX_CHUNK : file_id
    FILE o|..o{ AI_METADATA : file_id
    FILE o|..o{ AI_TASK : file_id
    USER o|..o{ AI_TASK : user_id
```

job保存源hash、generation、pipeline、租约/重试及固定错误码；document保存成功来源、模型/digest/维数和提取类型。chunk主键为file_id/ordinal，保存rune位移、正文和向量；它没有单独的generation列，发布时在核对job/document代次后原子替换。搜索只消费当前有效来源并再次检查资源权限。ai_task是手动AI动作历史，不是后台可靠队列。

### FRP设备、配置与运行资源

```mermaid
erDiagram
    USER o|..o{ DEVICE : user_id
    DEVICE o|..o| AGENT_BINDING : device_id
    USER o|..o{ AGENT_BINDING : owner_id
    DEVICE o|..o{ AGENT_COMMAND : device_id
    USER o|..o{ FRP_SERVER : user_id
    FRP_SERVER o|..o{ FRP_SERVER_REVISION : server_id
    FRP_SERVER_REVISION o|..o{ FRP_SERVER : revision_id
    DEVICE o|..o{ FRP_MAPPING : device_id
    FRP_SERVER o|..o{ FRP_MAPPING : server_id
    DEVICE o|..o{ FRP_CONFIG : device_id
    FRP_SERVER o|..o{ FRP_CONFIG : server_id
    FRP_SERVER_REVISION o|..o{ FRP_CONFIG : server_revision_id
    USER o|..o{ FRP_RESERVATION : owner_id
    DEVICE o|..o{ FRP_RESERVATION : device_id
    FRP_SERVER o|..o{ FRP_RESERVATION : server_id
    FRP_CONFIG o|..o{ FRP_RESERVATION : config_id
```

agent_binding保存一次注册码/设备凭据摘要，不保存可直接当作用户JWT的设备身份。agent_command保存request_id、动作、固定配置摘要、领取/执行租约及终态，凭据轮换后旧代次不能任意确认新命令。设备/用户变更相关的5个SQL触发器和检查过程参与身份边界，完整定义及版本仍由迁移程序校验。

服务器及其revision区分当前身份与历史配置来源；配置历史和运行占用不因编辑/删除映射自动消失。frp_reservation保存部署配置、设备/凭据、服务器作用域与资源，可信清除首次回执才释放；未知/离线占用保留。frp_mapping_pool是分配锁锚点，frp_reservation_schema是协议版本标记，不伪造与每条映射的外键关系。

### 审计、配置与迁移控制

operation_log中的user_id/file_id是保留历史身份的逻辑引用，永久删除文件不级联清空审计。system_setting是有白名单、范围验证和CAS/事务审计的键值配置；个人键与管理员系统键的读写边界不同。两个迁移账本、file_namespace及策略/池锚点没有额外跨表物理外键，其存在不能被图中的业务关系隐去。

## 事务、时间与演进

新写入在事务中核对资源、容量、版本和审计；物理文件由私有候选、持久登记、摘要与受控发布协调，不假设SQL能回滚磁盘。读租约只保留对象，资源授权每次操作另查。多个用户/命名范围按稳定顺序加锁；请求epoch、版本和CAS阻止迟到请求覆盖新意图。

服务器连接和新业务时间遵循明确UTC策略；照片captured_at_local表示相机本地日历、capture_offset另存，不能把它当UTC列。历史时间转换需要明确来源与受审请求，不能按列名自动改写。结构变更经过版本化计划、目标/结构摘要核对及逐步账本，生产启动拒绝未知结构，不静默AutoMigrate。MySQL DDL不是普通业务事务回滚，恢复窗口和SQL/文件备份须按[迁移与恢复证据](../remediation/G10-ACCEPTANCE.md)处理。

本数据字典证明隔离环境的当前结构，不是生产库的快照或迁移授权。旧未登记对象、孤立旧关联、真实部署规模和操作者凭据仍有各自边界；不以图中的关系宣称历史数据均已清洗。

## 跨环境制品复核

G11提交7fdbe204的实际Linux CI按正式迁移导出40表/3外键/111路由，checkout为干净merge 6c634c88。已下载真实artifact 15791200095并核对GitHub给出的ZIP SHA-256，所有表/310列/107索引/3外键、路由、迁移账本及所选源码摘要与本机MySQL8.4.13清单完全相同。五个trigger与一个routine仅DEFINER分别为本机测试账号cloudnest_test@127.0.0.1和CI测试账号cloudnest_test@%，定义摘要及其他元数据相同；两个原始目录不被改写，完整结构指纹不被伪称相同。见[实际制品比较](data/ci-inventory-comparison.json)。这次明确解释测试账号差异，不改变生产审计的定义/权限检查。
