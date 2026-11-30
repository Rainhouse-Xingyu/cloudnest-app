# 基础模型版本迁移

G10 将生产路径的 GORM AutoMigrate 替换为固定版本计划和执行器。当前版本 `20261130_01_model_schema`，内置 SQL 基线仍为 `20261129_01_model_baseline`（47 条、38 表、5 触发器、1 过程、3 种子）。活动文件名和两张存储引用外键保持各自独立版本与维护命令。此文不是对生产库的升级授权；本轮只操作隔离测试数据库。

## 操作顺序

先停止全部旧、新服务实例和其他写入者，备份 SQL、物理文件、受保护配置及密钥，并在备份副本演练。选定同一个 MySQL 实例、数据库和迁移账号；不要在生成计划后换账号或目标。迁移账号需要相应建表、ALTER、触发器、过程和 DML 权限，以及完整的元数据可见性；普通运行账号不因此获得 DDL 权限。

在已配置正确 `MYSQL_DSN` 的私有目录中，使用此前不存在的计划文件：

```sh
umask 077
./cloudnest audit-schema > before-schema.json
./cloudnest plan-model-migrations > model-plan.json
# 操作者审核目标、before_schema_sha256、actions 和 review_sql。
./cloudnest apply-model-migrations < model-plan.json
./cloudnest audit-file-names
./cloudnest migrate-file-names
./cloudnest audit-storage-references
./cloudnest migrate-storage-references
./cloudnest audit-schema > after-schema.json
```

规划和应用基础模型只需要数据库配置，不启动 Redis、HTTP、AI worker，也不要求 JWT、DATA_DIR 或读取 FRP 密钥文件。普通服务启动以及其他写维护命令要求基础模型账本完成；各自的文件、Agent 等检查继续生效。新安装后才对空用户表运行 `bootstrap-admin`；升级已有库不会创建管理员、修改密码或重置角色。账号恢复仍使用[独立维护流程](ACCOUNT-RECOVERY.md)。

`migrate` 现在只是 `apply-model-migrations` 的别名，同样必须从非终端 stdin 读取版本 2 计划。裸 `migrate` 不再推导并执行 ORM 变更。旧的 `plan-model-schema` 继续仅生成版本 1 审查材料，不能交给 apply；[版本 1 的只读性质](MODEL-SCHEMA-PLAN.md)保持不变。

## 计划与执行边界

版本 2 计划绑定服务器 UUID/版本、数据库、CURRENT_USER、两轮可见结构审计的 SHA、迁移程序/目录校验值、明确动作，以及断点计划和步骤。执行器在同一连接取得数据库范围的 `GET_LOCK(...,0)`，重新规划并比较全部字段；过期、跨目标、伪造动作或改写 review_sql 均拒绝，尚未开始创建账本。公开 SHA 是损坏/变更校验，不是签名或身份认证。

执行 SQL 来自程序内固定定义，输入中的 review_sql 仅供审查。只支持 MySQL 8 家族、至少 8.0.16、InnoDB、预期 utf8mb4 结构，并要求全局及会话外键检查开启。已有列核对固定定义，归一化与表默认相同的显式字符集/排序规则前缀；已核实的文件名VARCHAR(255) utf8mb4_bin NOT NULL变体保留原比较规则并将实际定义写入指纹。旧版 upload_task.status 只允许已知注释差异。其他未知列、同名错误索引/外键/触发器/过程、表选项漂移不自动覆盖。已出现的独立文件名/引用步骤必须匹配精确定义，已有账本必须匹配。允许其自身 DDL 已落地但尚未补记账本的恢复窗口；普通服务仍由独立检查要求所有步骤完成。见[排序规则兼容及复现](MODEL-MIGRATION-COLLATION.md)。

旧库定义来自两个实际隔离初始化器的导出：原始 `cbad48b`（21 表）和 `6e2c879`（38 表）。对应冻结文件分别为 `20261021_00_legacy_models.json` 和 `20261114_00_legacy_models.json`。执行器允许明确的缺表/加列/加索引、旧状态注释更新以及已知 FRP 索引替换；不会删除历史业务行、解析配置明文、猜测服务器关联或把旧空间根指向历史文件。新加 auth_version 默认 0，已有撤销版本保留。

启用唯一索引前检查已有值；Live Photo 跨角色重复和 FRP 规范域名冲突直接拒绝，保留原行。旧配置先转换为 server_id=0、credential_id 空、kind=unknown 的不透明历史占用；未逐项预留的旧待执行命令标为 upgrade_requeue。历史转换、版本标记及其步骤在一个 DML 事务中完成，之后才移除已知旧全局 FRP 索引。已有非零旧关联或无版本标记却已有占用记录要求人工核对。

## 中断、恢复与漂移

执行前创建 `cloudnest_model_migration`，保存原始计划、计划 SHA、固定程序校验值、state=applying、step=0。每一步仅在实际定义/种子后置条件满足后推进。MySQL 的 CREATE/ALTER 独立提交，整个升级不是一个可回滚事务；见[隐式提交规则](https://dev.mysql.com/doc/refman/8.0/en/implicit-commit.html)。

如果 DDL 成功后进程被杀而检查点未写入，重新运行 `plan-model-migrations` 会输出绑定当前结构和原账本的 `mode=resume`。审核后再通过 stdin 应用：精确已落地对象不会重复创建；已记录前缀或剩余动作有漂移就拒绝。不能直接重放过期原计划，也不要编辑 step、删除账本或以 ORM 强行修复。

完成后记录表定义与身份对象指纹，state=complete。再次生成计划为 `mode=current`，应用是只读复核后返回。未完成、未知版本/程序、错误步骤/计划内容、缺失或漂移的模型对象会阻止新版启动；触发器正文另由现有 Agent 只读校验过程验证。运行检查不把 SELECT 账号升为迁移账号。

锁只协调同一 mysqld 上遵守协议的迁移器，不能阻止其他会话写入或 DDL；[GET_LOCK 的会话语义](https://dev.mysql.com/doc/refman/8.0/en/locking-functions.html)不等同于停服。取消/完成后恢复连接的 SQL mode、字符集和排序规则并释放锁，清理不确定的连接不回池。没有自动 down、线上迁移、跨服务器锁、真实断电或生产规模保证。回退仍需停服并审核 SQL/文件/密钥一致备份，不为旧程序删除字段或历史数据。

## 验证范围

专用 `integration,modelmigration` 套件在新建、受 guard 保护的 MySQL/Redis 中运行。已覆盖两代冻结旧结构的保留升级、实际进程 SIGKILL 后恢复、DDL 检查点间隙、FRP DML 回滚、计划/目标/结构变化拒绝、并发锁、错误账本、正式 CLI、受限账号和实际登录/上传/下载。测试 ORM 参考初始化器已移到 `integration` 构建标签内，生产入口不调用 AutoMigrate，参考初始化器不进入生产构建；参考目录导出仍单独比较原 47 条定义。

2026-11-30 首批本地21项21.05s/包23.741s通过；同版实际旧空间恢复22.79s、旧FRP升级12.56s通过，见[原验证账本](MODEL-MIGRATIONS-VALIDATION-20261130.json)。该提交完整后端随后暴露同义排序规则误判；修复后23项、12项受影响回归及三个实际旧版本初始化/升级演练通过，见[后续证据](MODEL-MIGRATION-COLLATION-20261130.json)。最早版本可用 scripts/test-original-model-upgrade.sh 重现：原始初始化器不改，明确SQL/磁盘夹具，当前生产CLI及路由验证，区别于原始main服务演练。修复提交CI另核对，不代表整个G10或Goal完成。
