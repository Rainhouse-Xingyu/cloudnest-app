# CloudNest 毕业设计交付材料

本目录面向评阅和答辩，按真实实现组织最终材料；`docs/remediation` 保留逐次整改、原始失败及测试来源。当前功能基准为 G10 的 `a2d60ec`，本分支为其上的独立 G11 文档与校验工具。G10/其他 PR 尚未合并，指定 G01/G02 正式 Review 仍按用户要求延后到原 Goal 完成后读取。

现有十一份可审阅稿：架构、技术选型、数据库、核心设计、REST API，以及AI、FRP、传输、安全报告、macOS说明和部署指南。连续最终演示仍在进行，不能把本目录存在当作整个项目验收完成。[REST核对记录](data/api-validation.json)明确列出111操作检查和字段来源复核的范围。

[基础验证记录](data/foundation-validation.json)包含实际迁移导出、CLI race、图形渲染与当前GiB验收来源。CI另执行文档结构/源码锚点、实际路由一致性和新的隔离空库正式初始化导出；旧提交的绿灯不能代替新提交结果。

基础提交7fdbe204的[精确CI收据](data/foundation-ci.json)已核实12项PR任务与两条push成功。分支创建的父提交另有Go模块DNS失败，新head push首次取消后原样重跑；原记录保留。已[下载并核对正式迁移制品](data/ci-inventory-comparison.json)，没有把只看任务状态称为结构比较。后续文档提交仍单独核查CI。

报告提交a68d390的[12项PR与push收据](data/reports-ci.json)、REST提交01e13f4的[独立CI收据](data/api-ci.json)均已核实成功。[两轮原生实录](../remediation/G11-NATIVE-ACCEPTANCE.md)包括实际模型/三隧道、64 MiB+173字节跨进程恢复、授权/分享/设置/CSV及原始失败；完整单轮连续演示仍开放。实测发现的[绑定时间响应](../remediation/LIVE-PHOTO-CREATE-TIME.md)已补充修复前失败与修复后真实数据库/原生回归，后续新提交CI单独验收。

| 序号 | 必需交付 | 当前状态 |
|---|---|---|
| 01 | [系统总体架构图与说明](01-architecture.md) | 可审阅稿；SVG已实际渲染检查 |
| 02 | [技术选型与架构设计](02-technology.md) | 可审阅稿；版本取自源码锁定值 |
| 03 | [数据库设计与ER](03-database.md)、[完整数据字典](DATABASE-DICTIONARY.md) | 正式初始化实测40表/310列/3物理外键 |
| 04 | [核心功能设计说明](04-core-design.md) | 可审阅稿；状态、事务、授权及恢复边界 |
| 05 | [REST API 文档](05-rest-api.md) | 可审阅稿；111操作请求/响应/错误、241项明确范围源码锚点；检查不代替行为测试 |
| 06 | [AI 检索原理与测试报告](06-ai-report.md) | 可审阅稿；固定质量评估、真实模型与失败例 |
| 07 | [FRP 功能设计与测试报告](07-frp-report.md) | 可审阅稿；隔离三隧道与独立历史公网证据 |
| 08 | [文件上传下载测试报告](08-transfer-report.md) | 可审阅稿；当前GiB跨进程恢复及资源观测 |
| 09 | [系统安全测试报告](09-security-report.md) | 可审阅稿；风险/反例矩阵，指定正式Review仍延后 |
| 10 | [macOS 客户端功能说明](10-macos-guide.md) | 可审阅稿；功能、键盘、实测与安装边界 |
| 11 | [系统部署、运行与备份恢复指南](11-deployment-guide.md) | 可审阅稿；正式初始化/升级、配置优先级和三类凭据隔离 |
| 12 | [毕业答辩演示流程与最终验收](12-defense-demo.md) | 两轮隔离实测已归档；完整单轮与总需求审计继续，不能列为全部通过 |

## 证据与使用方式

[数据库机器清单](data/database-catalog.json)来自一次性空库的正式版本二计划/执行、活动名称和存储引用迁移，不使用参考 AutoMigrate 初始化。实际得到40张表、310列、107个不同索引对象、3条物理外键、5个触发器和1个过程。原审计的140条索引元数据是多列索引的分量，不是140个不同索引。

[路由清单](data/routes.json)来自实际 `Container.NewRouter().Routes()`；注册前后结构指纹相同。它不描述所有请求体/响应体，也不代替资源授权或功能测试。路由一致性检查在仓库根目录执行：

```sh
cd cloudnest_go
go run ./cmd/contract-inventory --check ../docs/delivery/data/routes.json
```

命令不加载`.env`、不连接数据库/Redis、不运行HTTP处理器、不创建应用数据。新路由、遗漏、重复、额外JSON文档或超限输入均不能被静默接受。正式结构的复现必须使用 TESTING 中新建的一次性 MySQL/Redis 环境，再显式启用 `integration,delivery` 和 `TestDeliveryProductionInventory`；该用例会初始化自己的空库，绝不能指向已有项目库。导出文件通过 `CLOUDNEST_DELIVERY_INVENTORY` 指定新的绝对路径，已存在文件拒绝覆盖。

将原始导出转为本目录机器清单和数据字典：

```sh
python3 scripts/normalize-delivery-inventory.py /absolute/private-inventory.json docs/delivery
python3 scripts/render-delivery-diagrams.py docs/delivery/assets
python3 scripts/check-delivery.py
```

这些是仓库文档生成操作；不会把某台生产库自动认定为已审核、已迁移或已备份。所有性能数字须随测试报告给出源提交、硬件、数据、协议、规模和失败范围；历史成功不自动扩大到后续源码或所有部署环境。
