#!/usr/bin/env python3
"""Normalize the actual private production-schema export for design documents."""
import hashlib
import json
from pathlib import Path
import sys
import subprocess

source = Path(sys.argv[1])
out = Path(sys.argv[2]) if len(sys.argv)>2 else Path(__file__).resolve().parents[1] / 'docs/delivery'
out.mkdir(parents=True, exist_ok=True)
raw = source.read_bytes()
if len(raw) > 2 << 20:
    raise ValueError('inventory exceeds the reviewed documentation budget')
report = json.loads(raw)
repository = Path(__file__).resolve().parents[1]
selected = [repository / name for name in ('cloudnest_go/go.mod','cloudnest_go/go.sum','cloudnest_go/internal/app/container.go','cloudnest_go/internal/config/config.go','cloudnest_go/internal/middleware/auth.go')]
for directory in ('cloudnest_go/internal/store','cloudnest_go/model'):
    selected += [p for p in (repository/directory).glob('*.go') if not p.name.endswith('_test.go')]
selected += list((repository/'cloudnest_go/internal/store/migrations').glob('*.json'))
source_hashes = {}
for path in sorted(selected):
    name = path.relative_to(repository).as_posix()
    committed = subprocess.check_output(['git','show',report['source_head']+':'+name],cwd=repository)
    actual = path.read_bytes()
    if actual != committed:
        raise ValueError('inventory source differs from its recorded product revision: '+name)
    source_hashes[name] = hashlib.sha256(actual).hexdigest()
groups = {g['kind']: g for g in report['catalog']['groups']}
assert report['counts']['tables'] == 40 and report['counts']['foreign_keys'] == 3
assert report['catalog']['stable'] and report['route_registration_preserved_schema']
assert len(report['routes']) == 111


def records(kind):
    group = groups[kind]
    return [dict(zip((c.lower() for c in group['columns']), row)) for row in group['rows']]


purposes = {
    'user':'账户、启用状态与认证代次', 'role':'角色定义', 'user_role':'账户与角色的逻辑关联',
    'user_path_permission':'按用户自定义方法/路径授权', 'file':'逻辑文件、目录树与当前内容指针',
    'file_namespace':'命名和数量核验范围的事务锁键', 'file_permission':'单文件读写授权',
    'file_version':'文件版本与来源验证状态', 'workspace':'协作空间、所有者与实际根目录',
    'workspace_user':'空间成员及viewer/editor等角色', 'storage':'SHA-256标识的物理对象与托管状态',
    'storage_read_lease':'限期保留物理对象的读取租约', 'storage_garbage':'受控回收状态和证据',
    'storage_quota_policy':'容量/数量策略的锁锚点', 'user_storage_ledger':'用户逻辑用量及上传预留账本',
    'upload_task':'上传意图、代次、预留、终态与完成回执', 'upload_chunk':'已确认不可变分片的身份',
    'transfer_volume':'临时卷身份与共享容量配置', 'transfer_artifact':'上传候选、归档、缓存的持久登记与清理状态',
    'share':'分享码、提取码哈希、到期和下载次数', 'live_photo':'照片与视频的逻辑配对',
    'operation_log':'操作主体、对象、动作、结果与审计时间', 'system_setting':'系统/个人配置键值',
    'ai_metadata':'兼容的文件级OCR/标签/描述元数据', 'ai_task':'手动AI动作的结果历史',
    'ai_index_job':'持久索引意图、代次、租约和重试状态', 'ai_index_document':'成功索引的来源/模型/提取类型与文件级状态',
    'ai_index_chunk':'文本块、位移、向量与文件代次关联', 'device':'FRP设备资料与退役状态',
    'agent_binding':'独立设备凭据、一次注册码摘要与撤销状态', 'agent_command':'持久白名单命令、租约、幂等与回执',
    'frp_server':'服务器身份与当前登记状态', 'frp_server_revision':'服务器不可变版本和加密配置资料',
    'frp_mapping':'设备映射、服务器作用域及规范化冲突键', 'frp_mapping_pool':'映射资源分配的数据库锁锚点',
    'frp_config':'设备配置版本、服务器版本引用与加密文本', 'frp_reservation':'部署后保留的运行资源占用',
    'frp_reservation_schema':'运行占用协议版本标记', 'cloudnest_model_migration':'版本二基础模型执行计划与逐步恢复账本',
    'cloudnest_schema_migration':'独立名称/存储引用迁移的版本与摘要账本',
}
tables = records('tables')
assert set(purposes) == {r['table_name'] for r in tables}
columns = records('columns')
indexes = records('indexes')
keys = records('key_columns')
foreign = records('foreign_keys')
normalized = []
for row in tables:
    name = row['table_name']
    cols = [{k: c[k] for k in ('column_name','column_type','is_nullable','extra','character_set_name','collation_name','default_sha256')}
            for c in columns if c['table_name'] == name]
    ix = {}
    for entry in indexes:
        if entry['table_name'] != name:
            continue
        record = ix.setdefault(entry['index_name'], {'name':entry['index_name'], 'unique':entry['non_unique']=='0','type':entry['index_type'], 'visible':entry['is_visible'], 'columns':[]})
        record['columns'].append({'name':entry['column_name'],'prefix':entry['sub_part'],'order':entry['collation']})
    fks=[]
    for entry in foreign:
        if entry['table_name'] != name:
            continue
        components=[k for k in keys if k['table_name']==name and k['constraint_name']==entry['constraint_name']]
        fks.append({'name':entry['constraint_name'],'columns':[k['column_name'] for k in components],
                    'parent':entry['referenced_table_name'],'parent_columns':[k['referenced_column_name'] for k in components],
                    'on_update':entry['update_rule'],'on_delete':entry['delete_rule']})
    normalized.append({'name':name,'purpose':purposes[name],'engine':row['engine'],'collation':row['table_collation'],
                       'columns':cols,'indexes':list(ix.values()),'foreign_keys':fks})
result={'schema':1,'source_head':report['source_head'],'source_dirty':report.get('source_dirty',False),'scope':report['scope'],'model_version':report['model_version'],
        'source_files_sha256':source_hashes,'source_selection':'Pinned module, router, configuration, auth policy, production store/model sources and compiled migration JSON; includes platform/tagged files, not a compiler dependency manifest.',
        'model_program_checksum':report['model_program_checksum'],'raw_export_sha256':hashlib.sha256(raw).hexdigest(),
        'schema_fingerprint':report['catalog']['sha256'],'counts':report['counts'],'tables':normalized,
        'triggers':records('triggers'),'routines':records('routines'),'migration_ledger':records('migration_ledger'),
        'limits':'Actual private schema after production migrations, not production-user data. Physical foreign keys are explicit; other domain links are logical. Index count in the raw audit counts components, not distinct index objects.'}
data=out/'data';data.mkdir(exist_ok=True)
(data/'database-catalog.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')
routes=[{'method':r['method'],'path':r['path']} for r in report['routes']]
(data/'routes.json').write_text(json.dumps(routes,ensure_ascii=False,indent=2)+'\n')
lines=['# 数据字典（正式初始化后的实测结构）','',f"来源提交 `{report['source_head']}`，40张表、310列。这里不含用户数据；默认值仅记录于机器清单的表达式摘要，实际定义以版本化DDL为准。",'',
       '索引清单按索引对象归并多列；原始审计140条索引元数据行是索引分量，不能称为140个不同索引。物理外键只列实际落地的三条。','']
for table in normalized:
    lines += [f"## {table['name']}",'',table['purpose']+'。', '', '| 字段 | MySQL 类型 | 可空 | 附加属性 |','|---|---|---|---|']
    for c in table['columns']:
        lines.append('| `'+c['column_name']+'` | `'+c['column_type']+'` | '+('是' if c['is_nullable']=='YES' else '否')+' | '+(c['extra'] or '—')+' |')
    lines += ['', '| 索引 | 唯一 | 按顺序的字段 |','|---|---|---|']
    for ix in table['indexes']:
        parts=[str(c['name'])+(('('+c['prefix']+')') if c['prefix'] else '') for c in ix['columns']]
        lines.append('| `'+ix['name']+'` | '+('是' if ix['unique'] else '否')+' | `'+', '.join(parts)+'` |')
    if not table['indexes']:lines.append('| — | — | — |')
    for fk in table['foreign_keys']:
        lines += ['',f"物理外键 `{fk['name']}`：`{', '.join(fk['columns'])}` → `{fk['parent']}({', '.join(fk['parent_columns'])})`，UPDATE/DELETE均为{fk['on_update']}/{fk['on_delete']}。"]
    lines.append('')
(out/'DATABASE-DICTIONARY.md').write_text('\n'.join(lines).rstrip()+'\n')
print({'tables':len(normalized),'columns':sum(len(t['columns']) for t in normalized),'distinct_indexes':sum(len(t['indexes']) for t in normalized),'physical_foreign_keys':sum(len(t['foreign_keys']) for t in normalized),'routes':len(routes)})
