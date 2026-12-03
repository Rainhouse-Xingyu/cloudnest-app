# G10 客户端兼容与默认视觉格式补验

本批基于 `44e06102fcbc65aee478f0b22d6cce66b53539f0`，只改测试、资源采样器和文档；没有修改业务实现、数据库或已有模型。

## Linux SQL 客户端修复

首次升级任务 [141167472852](https://github.com/Rainhouse-Xingyu/cloudnest-app/actions/runs/46205608287/job/141167472852) 于 2026-11-29 00:19:34 UTC 失败：`mysqldump: [ERROR] unknown option '--no-login-paths'.`。MySQL 8.4 本机通过不能代替 8.0 的远端结果。

删除不兼容的选项，保留 `--no-defaults`，同时将 `MYSQL_TEST_LOGIN_FILE` 指向本次新建私有目录中的不存在路径；主机和受守卫的测试容器两条路径都如此处理。该变量是 MySQL 8.0 [官方支持的登录文件覆盖机制](https://dev.mysql.com/doc/refman/8.0/en/environment-variables.html)，避免读取操作者的 `.mylogin.cnf`。没有改 HOME 或系统配置。测试密码仅属于合成隔离库，不将测试命令当作生产凭据方案。

修复后的完整本机升级/SQL与文件恢复演练再次通过：用例18.91s、包21.732s，SQL62405字节，损坏拒绝、旧服务恢复、结构相同及重新升级断言全部保留。原44e失败仍保留；修复后Linux结果按后续提交独立核对。原[恢复报告](WORKSPACE-UPGRADE-RECOVERY-20261129.json)及[账本](WORKSPACE-UPGRADE-VALIDATION-20261129.json)保持原轮次证据，不用本轮哈希覆盖它们。

44e的其余CI已逐项核对：两平台原生通过（完整219.310s/159.770s，非UTC11.358s/10.771s），完整后端446.496s、网络97.664s，Agent/Keychain/HEIF/漏洞任务通过。AI新筛选实际执行50项、零跳过、104.383s；从步骤日志确认摘要源/撤权/回收竞态、生成请求体限制、原子摘要/审计回滚/损坏源/提供方隐私等用例确实运行。此处不把升级任务的失败隐藏为全部CI绿色。

## 当前默认模型的格式测试

WebP/BMP/HEIF 真实模型测试原先硬编码旧4B模型，无法验证当前部署缺省。现在与其他真实模型测试一样，读取 `CLOUDNEST_TEST_IMAGE_VISION_MODEL`，为空时使用 `config.DefaultVisionModel`；工作器、手动OCR路由与来源模型断言一致。未改生产默认值或放松质量断言。

本轮没有设置模型覆盖变量，使用 `qwen3-vl:2b-instruct`、`qwen3-embedding:0.6b` 和真实 Ollama 0.40.17，在8GiB M1上串行执行：

| 实际用例 | 秒 | 核对内容 |
| --- | --- | --- |
| HEIF | 31.64 | 原生像素解码、Laptop/5999/IP文字、真实向量与语义召回、跨用户空结果、手动OCR、JPEG缩略图与读租约释放 |
| WebP | 14.24 | 同一发票文字、向量、真实语义来源、跨用户空结果与租约释放 |
| BMP | 8.26 | 同一发票文字、向量、真实语义来源、跨用户空结果与租约释放 |

三项全部通过、零跳过，包56.957s。独立原生解码测试1.30s/包2.792s通过，覆盖EXIF和大尺寸合成图。575项Go/Swift/C/头文件、测试工具及实际原生运行时哈希在推理前后完全一致；推理时没有其他本机构建或推理任务。

HEIF运行时使用仓库Linux CI同样的固定libheif/libde265修订和构建选项；下载归档校验SHA，仅安装到私有运行时。关闭外部插件，内建HEVC解码，助手版本 `cloudnest-heif 1 libheif 1.23.2`。构建工具/原生库/模型来源与日志摘要见[本轮证据](G10-COMPATIBILITY-20261129.json)。Go漏洞扫描不覆盖原生C依赖，不能据此宣称原生供应链审计已完成。

资源采样增加助手进程名，仍只读 `/api/ps` 和不带参数的进程名/RSS。两秒采样可能漏掉短命助手，RSS与提供方VRAM不是硬峰值。三种格式均来自合成发票，不是新增独立自然照片质量集。尾部误匹配、聚合资源、长文、完整迁移版本化及G10/G11其他工作继续。

复现（先准备隔离MySQL/Redis、实际模型和原生助手）：

```sh
CLOUDNEST_TEST_AI_MODEL=1 \
CLOUDNEST_TEST_HEIF_HELPER=/absolute/cloudnest-heif \
python3 scripts/test-macos-backend.py \
  --go-tags integration,aimodel,heifmodel \
  --filter '^TestAITextLive(WebP|BMP|HEIF)UsesPixelsAndRealSemanticSearch$'
```
