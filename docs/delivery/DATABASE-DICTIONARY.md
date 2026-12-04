# 数据字典（正式初始化后的实测结构）

来源提交 `a2d60ec7a3d552265c4346decbe343d32fce1a4f`，40张表、310列。这里不含用户数据；默认值仅记录于机器清单的表达式摘要，实际定义以版本化DDL为准。

索引清单按索引对象归并多列；原始审计140条索引元数据行是索引分量，不能称为140个不同索引。物理外键只列实际落地的三条。

## agent_binding

独立设备凭据、一次注册码摘要与撤销状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `device_id` | `bigint` | 否 | — |
| `owner_id` | `bigint` | 否 | — |
| `enrollment_id` | `char(32)` | 是 | — |
| `enrollment_digest` | `binary(32)` | 是 | — |
| `enrollment_expires` | `datetime(6)` | 是 | — |
| `credential_id` | `char(32)` | 是 | — |
| `credential_digest` | `binary(32)` | 是 | — |
| `last_seen_at` | `datetime(6)` | 是 | — |
| `client_version` | `varchar(64)` | 否 | — |
| `runtime_report` | `varchar(640)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `device_id` |
| `idx_agent_binding_owner_id` | 否 | `owner_id` |
| `uq_agent_credential_id` | 是 | `credential_id` |
| `uq_agent_enrollment_id` | 是 | `enrollment_id` |

## agent_command

持久白名单命令、租约、幂等与回执。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `char(32)` | 否 | — |
| `device_id` | `bigint` | 否 | — |
| `credential_id` | `char(32)` | 否 | — |
| `request_id` | `char(32)` | 否 | — |
| `action` | `varchar(24)` | 否 | — |
| `requested_config_id` | `bigint` | 否 | — |
| `config_id` | `bigint` | 否 | — |
| `config_sha256` | `char(64)` | 否 | — |
| `status` | `varchar(16)` | 否 | — |
| `attempts` | `bigint` | 否 | — |
| `claim_id` | `char(32)` | 否 | — |
| `lease_id` | `char(32)` | 否 | — |
| `lease_expires` | `datetime(6)` | 是 | — |
| `expires_at` | `datetime(6)` | 否 | — |
| `created_at` | `datetime(6)` | 否 | — |
| `completed_at` | `datetime(6)` | 是 | — |
| `diagnostic_data` | `varchar(512)` | 否 | — |
| `result_code` | `varchar(32)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `ix_agent_pending` | 否 | `device_id, status, created_at` |
| `uq_agent_request` | 是 | `device_id, request_id` |

## ai_index_chunk

文本块、位移、向量与文件代次关联。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `file_id` | `bigint` | 否 | — |
| `ordinal` | `bigint` | 否 | — |
| `start_rune` | `bigint` | 否 | — |
| `end_rune` | `bigint` | 否 | — |
| `content` | `text` | 否 | — |
| `vector` | `varbinary(16384)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `file_id, ordinal` |

## ai_index_document

成功索引的来源/模型/提取类型与文件级状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `extraction_kind` | `varchar(32)` | 否 | — |
| `vision_model` | `varchar(200)` | 否 | — |
| `vision_digest` | `char(64)` | 否 | — |
| `has_ocr` | `tinyint(1)` | 否 | — |
| `captured_at_local` | `datetime(6)` | 是 | — |
| `capture_offset` | `varchar(6)` | 否 | — |
| `visual_description` | `varchar(4096)` | 否 | — |
| `visual_tags` | `varchar(4096)` | 否 | — |
| `file_id` | `bigint` | 否 | — |
| `generation` | `bigint` | 否 | — |
| `source_hash` | `char(64)` | 否 | — |
| `pipeline` | `varchar(64)` | 否 | — |
| `embedding_model` | `varchar(200)` | 否 | — |
| `model_digest` | `char(64)` | 否 | — |
| `dimensions` | `bigint` | 否 | — |
| `chunk_count` | `bigint` | 否 | — |
| `text_bytes` | `bigint` | 否 | — |
| `indexed_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `file_id` |

## ai_index_job

持久索引意图、代次、租约和重试状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `file_id` | `bigint` | 否 | — |
| `generation` | `bigint` | 否 | — |
| `source_hash` | `char(64)` | 否 | — |
| `pipeline` | `varchar(64)` | 否 | — |
| `status` | `varchar(20)` | 否 | — |
| `attempts` | `bigint` | 否 | — |
| `available_at` | `datetime(6)` | 否 | — |
| `lease_until` | `datetime(6)` | 是 | — |
| `lease_token` | `char(64)` | 否 | — |
| `error_code` | `varchar(64)` | 否 | — |
| `updated_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `file_id` |
| `idx_ai_index_expiry` | 否 | `lease_until` |
| `idx_ai_index_ready` | 否 | `pipeline, status, available_at` |

## ai_metadata

兼容的文件级OCR/标签/描述元数据。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `source_hash` | `char(64)` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `file_id` | `bigint` | 否 | — |
| `tags` | `varchar(255)` | 是 | — |
| `description` | `text` | 是 | — |
| `ocr_text` | `text` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |

## ai_task

手动AI动作的结果历史。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 是 | — |
| `file_id` | `bigint` | 是 | — |
| `task_type` | `varchar(50)` | 是 | — |
| `status` | `varchar(20)` | 是 | — |
| `result` | `text` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_ai_task_file_id` | 否 | `file_id` |
| `idx_ai_task_user_id` | 否 | `user_id` |

## cloudnest_model_migration

版本二基础模型执行计划与逐步恢复账本。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `version` | `varchar(64)` | 否 | — |
| `program_checksum` | `char(64)` | 否 | — |
| `plan_sha` | `char(64)` | 否 | — |
| `plan_json` | `longtext` | 否 | — |
| `state` | `varchar(16)` | 否 | — |
| `step` | `bigint unsigned` | 否 | — |
| `tables_sha` | `char(64)` | 否 | — |
| `objects_sha` | `char(64)` | 否 | — |
| `created_at` | `datetime(6)` | 否 | DEFAULT_GENERATED |
| `updated_at` | `datetime(6)` | 否 | DEFAULT_GENERATED on update CURRENT_TIMESTAMP(6) |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `version` |

## cloudnest_schema_migration

独立名称/存储引用迁移的版本与摘要账本。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `version` | `varchar(96)` | 否 | — |
| `checksum` | `char(64)` | 否 | — |
| `applied_at` | `datetime(6)` | 否 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `version` |

## device

FRP设备资料与退役状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `retired_at` | `datetime(6)` | 是 | — |
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 否 | — |
| `device_name` | `varchar(100)` | 是 | — |
| `device_ip` | `varchar(50)` | 是 | — |
| `status` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_device_retired_at` | 否 | `retired_at` |
| `idx_device_user_id` | 否 | `user_id` |

## file

逻辑文件、目录树与当前内容指针。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 否 | — |
| `filename` | `varchar(255)` | 否 | — |
| `parent_id` | `bigint` | 是 | — |
| `is_folder` | `tinyint` | 是 | — |
| `file_type` | `varchar(50)` | 是 | — |
| `size` | `bigint` | 是 | — |
| `storage_id` | `bigint` | 是 | — |
| `workspace_id` | `bigint` | 是 | — |
| `current_version` | `bigint` | 是 | — |
| `is_deleted` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |
| `update_time` | `datetime` | 是 | DEFAULT_GENERATED on update CURRENT_TIMESTAMP |
| `cn_active_scope_v1` | `bigint` | 是 | VIRTUAL GENERATED |
| `cn_active_name_v1` | `varchar(255)` | 是 | VIRTUAL GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_cn_file_storage_v1` | 否 | `storage_id` |
| `idx_file_parent_id` | 否 | `parent_id` |
| `idx_file_user_id` | 否 | `user_id` |
| `idx_file_workspace_id` | 否 | `workspace_id` |
| `uq_file_active_name_v1` | 是 | `cn_active_scope_v1, cn_active_name_v1` |

物理外键 `cn_file_storage_v1`：`storage_id` → `storage(id)`，UPDATE/DELETE均为RESTRICT/RESTRICT。

## file_namespace

命名和数量核验范围的事务锁键。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `namespace_key` | `varchar(64)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `namespace_key` |

## file_permission

单文件读写授权。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `file_id` | `bigint` | 否 | — |
| `user_id` | `bigint` | 否 | — |
| `permission` | `enum('read','write','download')` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_file_permission_file_id` | 否 | `file_id` |
| `idx_file_permission_user_id` | 否 | `user_id` |

## file_version

文件版本与来源验证状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `file_id` | `bigint` | 否 | — |
| `version` | `bigint` | 否 | — |
| `source_verified` | `tinyint(1)` | 否 | — |
| `file_type` | `varchar(50)` | 是 | — |
| `storage_id` | `bigint` | 否 | — |
| `size` | `bigint` | 是 | — |
| `create_user` | `bigint` | 是 | — |
| `comment` | `varchar(255)` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_cn_version_storage_v1` | 否 | `storage_id` |
| `idx_file_version` | 是 | `file_id, version` |

物理外键 `cn_version_storage_v1`：`storage_id` → `storage(id)`，UPDATE/DELETE均为RESTRICT/RESTRICT。

## frp_config

设备配置版本、服务器版本引用与加密文本。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `server_id` | `bigint` | 否 | — |
| `server_revision_id` | `bigint` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `device_id` | `bigint` | 是 | — |
| `config_text` | `text` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_frp_config_server_id` | 否 | `server_id` |
| `idx_frp_config_server_revision_id` | 否 | `server_revision_id` |

## frp_mapping

设备映射、服务器作用域及规范化冲突键。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `server_id` | `bigint` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `device_id` | `bigint` | 否 | — |
| `local_port` | `bigint` | 否 | — |
| `remote_port` | `bigint` | 否 | — |
| `domain` | `varchar(100)` | 是 | — |
| `status` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |
| `cn_domain_key_v1` | `varchar(108)` | 是 | STORED GENERATED |
| `cn_port_key_v2` | `bigint` | 是 | STORED GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_frp_mapping_server_id` | 否 | `server_id` |
| `uq_frp_domain_v2` | 是 | `server_id, cn_domain_key_v1` |
| `uq_frp_port_v2` | 是 | `server_id, cn_port_key_v2` |

## frp_mapping_pool

映射资源分配的数据库锁锚点。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |

## frp_reservation

部署后保留的运行资源占用。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `owner_id` | `bigint` | 否 | — |
| `device_id` | `bigint` | 否 | — |
| `credential_id` | `varchar(32)` | 否 | — |
| `reference` | `varchar(64)` | 否 | — |
| `config_id` | `bigint` | 否 | — |
| `server_id` | `bigint` | 否 | — |
| `kind` | `varchar(8)` | 否 | — |
| `resource` | `varchar(253)` | 否 | — |
| `reconciled_at` | `datetime(6)` | 是 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_frp_reservation_config_id` | 否 | `config_id` |
| `idx_frp_reservation_owner_id` | 否 | `owner_id` |
| `ix_frp_reservation_generation` | 否 | `device_id, credential_id` |
| `ix_frp_reservation_resource` | 否 | `server_id, kind, resource` |
| `uq_frp_reservation_reference` | 是 | `reference, kind, resource` |

## frp_reservation_schema

运行占用协议版本标记。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | — |
| `version` | `bigint` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |

## frp_server

服务器身份与当前登记状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 否 | — |
| `address` | `varchar(253)` | 否 | — |
| `port` | `bigint` | 否 | — |
| `revision_id` | `bigint` | 否 | — |
| `enabled` | `tinyint(1)` | 否 | — |
| `created_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_frp_server_user_id` | 否 | `user_id` |
| `uq_frp_server_endpoint` | 是 | `address, port` |

## frp_server_revision

服务器不可变版本和加密配置资料。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `server_id` | `bigint` | 否 | — |
| `data` | `text` | 否 | — |
| `created_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_frp_server_revision_server_id` | 否 | `server_id` |

## live_photo

照片与视频的逻辑配对。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `image_file_id` | `bigint` | 否 | — |
| `video_file_id` | `bigint` | 否 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `uq_live_photo_image_v1` | 是 | `image_file_id` |
| `uq_live_photo_video_v1` | 是 | `video_file_id` |

## operation_log

操作主体、对象、动作、结果与审计时间。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 是 | — |
| `file_id` | `bigint` | 是 | — |
| `action` | `varchar(50)` | 否 | — |
| `status` | `varchar(20)` | 否 | — |
| `detail` | `varchar(500)` | 是 | — |
| `client_ip` | `varchar(64)` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_operation_log_action` | 否 | `action` |
| `idx_operation_log_file_id` | 否 | `file_id` |
| `idx_operation_log_user_id` | 否 | `user_id` |

## role

角色定义。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `role_name` | `varchar(50)` | 否 | — |
| `description` | `varchar(255)` | 是 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `uni_role_role_name` | 是 | `role_name` |

## share

分享码、提取码哈希、到期和下载次数。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `file_id` | `bigint` | 是 | — |
| `user_id` | `bigint` | 是 | — |
| `share_code` | `varchar(20)` | 是 | — |
| `passcode_hash` | `varchar(60)` | 否 | — |
| `max_downloads` | `bigint` | 否 | — |
| `download_count` | `bigint` | 否 | — |
| `expire_time` | `datetime` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `uni_share_share_code` | 是 | `share_code` |

## storage

SHA-256标识的物理对象与托管状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `managed` | `tinyint(1)` | 否 | — |
| `managed_root` | `varchar(500)` | 否 | — |
| `managed_path` | `varchar(500)` | 否 | — |
| `orphaned_at` | `datetime(6)` | 是 | — |
| `gc_token` | `char(64)` | 否 | — |
| `gc_path` | `varchar(500)` | 否 | — |
| `quarantined_at` | `datetime(6)` | 是 | — |
| `state` | `varchar(24)` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `file_hash` | `char(64)` | 否 | — |
| `file_path` | `varchar(500)` | 否 | — |
| `file_size` | `bigint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_storage_gc` | 否 | `managed, state` |
| `uni_storage_file_hash` | 是 | `file_hash` |

## storage_garbage

受控回收状态和证据。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `token` | `char(64)` | 否 | — |
| `storage_id` | `bigint` | 否 | — |
| `root` | `varchar(500)` | 否 | — |
| `original_path` | `varchar(500)` | 否 | — |
| `trash_path` | `varchar(500)` | 否 | — |
| `file_hash` | `char(64)` | 否 | — |
| `file_size` | `bigint` | 否 | — |
| `status` | `varchar(24)` | 否 | — |
| `created_at` | `datetime(6)` | 否 | DEFAULT_GENERATED |
| `completed_at` | `datetime(6)` | 是 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `token` |
| `idx_storage_garbage_status` | 否 | `status` |
| `idx_storage_garbage_storage_id` | 否 | `storage_id` |

## storage_quota_policy

容量/数量策略的锁锚点。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `tinyint` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |

## storage_read_lease

限期保留物理对象的读取租约。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `token` | `char(64)` | 否 | — |
| `storage_id` | `bigint` | 否 | — |
| `expires_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `token` |
| `idx_storage_read_lease_expires_at` | 否 | `expires_at` |
| `idx_storage_read_lease_storage_id` | 否 | `storage_id` |

物理外键 `fk_storage_read_lease_storage`：`storage_id` → `storage(id)`，UPDATE/DELETE均为RESTRICT/RESTRICT。

## system_setting

系统/个人配置键值。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `setting_key` | `varchar(100)` | 是 | — |
| `setting_value` | `varchar(255)` | 是 | — |
| `description` | `varchar(255)` | 是 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `uni_system_setting_setting_key` | 是 | `setting_key` |

## transfer_artifact

上传候选、归档、缓存的持久登记与清理状态。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `cache_key` | `char(64)` | 是 | — |
| `transfer_epoch` | `bigint` | 否 | — |
| `token` | `char(64)` | 否 | — |
| `volume_id` | `char(64)` | 否 | — |
| `relative_path` | `varchar(500)` | 否 | — |
| `user_id` | `bigint` | 否 | — |
| `task_id` | `bigint` | 否 | — |
| `kind` | `varchar(16)` | 否 | — |
| `state` | `varchar(16)` | 否 | — |
| `bytes` | `bigint` | 否 | — |
| `size` | `bigint` | 否 | — |
| `sha256` | `char(64)` | 否 | — |
| `device` | `bigint unsigned` | 否 | — |
| `inode` | `bigint unsigned` | 否 | — |
| `expires_at` | `datetime(6)` | 否 | — |
| `created_at` | `datetime(6)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `token` |
| `idx_transfer_artifact_task_id` | 否 | `task_id` |
| `idx_transfer_artifact_user_id` | 否 | `user_id` |
| `idx_transfer_cache` | 是 | `volume_id, cache_key` |
| `idx_transfer_path` | 是 | `volume_id, relative_path` |
| `idx_transfer_reconcile` | 否 | `volume_id, state, expires_at` |

## transfer_volume

临时卷身份与共享容量配置。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `char(64)` | 否 | — |
| `root_path` | `varchar(500)` | 否 | — |
| `limit_bytes` | `bigint` | 否 | — |
| `min_free_bytes` | `bigint` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |

## upload_chunk

已确认不可变分片的身份。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `artifact_token` | `char(64)` | 否 | — |
| `sha256` | `char(64)` | 否 | — |
| `md5` | `char(32)` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `upload_id` | `varchar(100)` | 否 | — |
| `chunk_index` | `bigint` | 否 | — |
| `chunk_size` | `bigint` | 是 | — |
| `chunk_path` | `varchar(500)` | 是 | — |
| `status` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_upload_chunk` | 是 | `upload_id, chunk_index` |
| `idx_upload_chunk_artifact_token` | 否 | `artifact_token` |

## upload_task

上传意图、代次、预留、终态与完成回执。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `version_file_id` | `bigint` | 是 | — |
| `version_base` | `bigint` | 否 | — |
| `version_comment` | `varchar(255)` | 否 | — |
| `quota_user_id` | `bigint` | 是 | — |
| `transfer_epoch` | `bigint` | 否 | — |
| `transfer_protocol` | `smallint` | 否 | — |
| `transfer_volume` | `char(64)` | 否 | — |
| `merge_artifact` | `char(64)` | 否 | — |
| `chunk_protocol` | `smallint` | 否 | — |
| `result_version` | `smallint` | 否 | — |
| `result_file_id` | `bigint` | 是 | — |
| `result_json` | `text` | 是 | — |
| `contract_version` | `smallint` | 否 | — |
| `reserved_bytes` | `bigint` | 否 | — |
| `parent_id` | `bigint` | 否 | — |
| `expires_at` | `datetime(6)` | 是 | — |
| `id` | `bigint` | 否 | auto_increment |
| `upload_id` | `varchar(100)` | 否 | — |
| `user_id` | `bigint` | 是 | — |
| `filename` | `varchar(255)` | 是 | — |
| `total_size` | `bigint` | 是 | — |
| `chunk_size` | `bigint` | 是 | — |
| `total_chunks` | `bigint` | 是 | — |
| `uploaded_chunks` | `bigint` | 是 | — |
| `status` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_upload_quota` | 否 | `user_id, contract_version, status, expires_at` |
| `idx_upload_task_expires_at` | 否 | `expires_at` |
| `idx_version_upload_quota` | 否 | `quota_user_id, contract_version, status, expires_at` |
| `idx_version_upload_target` | 否 | `version_file_id, status, expires_at` |
| `uni_upload_task_upload_id` | 是 | `upload_id` |

## user

账户、启用状态与认证代次。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `auth_version` | `bigint unsigned` | 否 | — |
| `id` | `bigint` | 否 | auto_increment |
| `username` | `varchar(50)` | 否 | — |
| `password` | `varchar(255)` | 否 | — |
| `email` | `varchar(100)` | 是 | — |
| `status` | `tinyint` | 是 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |
| `update_time` | `datetime` | 是 | DEFAULT_GENERATED on update CURRENT_TIMESTAMP |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `uni_user_username` | 是 | `username` |

## user_path_permission

按用户自定义方法/路径授权。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 否 | — |
| `path` | `varchar(255)` | 否 | — |
| `method` | `varchar(10)` | 否 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_user_path_method` | 是 | `user_id, path, method` |
| `idx_user_path_permission_user_id` | 否 | `user_id` |

## user_role

账户与角色的逻辑关联。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `user_id` | `bigint` | 否 | — |
| `role_id` | `bigint` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_user_role_role_id` | 否 | `role_id` |
| `idx_user_role_user_id` | 否 | `user_id` |

## user_storage_ledger

用户逻辑用量及上传预留账本。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `user_id` | `bigint` | 否 | — |
| `used_bytes` | `bigint` | 否 | — |
| `reserved_bytes` | `bigint` | 否 | — |
| `unmetered_refs` | `bigint` | 否 | — |
| `accounting_valid` | `tinyint(1)` | 否 | — |
| `revision` | `bigint unsigned` | 否 | — |
| `updated_at` | `datetime(6)` | 否 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `user_id` |

## workspace

协作空间、所有者与实际根目录。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `name` | `varchar(100)` | 否 | — |
| `root_file_id` | `bigint` | 是 | — |
| `owner_id` | `bigint` | 否 | — |
| `create_time` | `datetime` | 是 | DEFAULT_GENERATED |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_workspace_owner_id` | 否 | `owner_id` |
| `uq_workspace_root_v1` | 是 | `root_file_id` |

## workspace_user

空间成员及viewer/editor等角色。

| 字段 | MySQL 类型 | 可空 | 附加属性 |
|---|---|---|---|
| `id` | `bigint` | 否 | auto_increment |
| `workspace_id` | `bigint` | 否 | — |
| `user_id` | `bigint` | 否 | — |
| `role` | `varchar(20)` | 否 | — |

| 索引 | 唯一 | 按顺序的字段 |
|---|---|---|
| `PRIMARY` | 是 | `id` |
| `idx_ws_user` | 是 | `workspace_id, user_id` |
