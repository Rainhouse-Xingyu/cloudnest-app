#!/usr/bin/env python3
"""Check published delivery structures and source anchors; not a functional test."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import xml.etree.ElementTree as E

ROOT=Path(__file__).resolve().parents[1]
DELIVERY=ROOT/'docs/delivery'
catalog=json.loads((DELIVERY/'data/database-catalog.json').read_text())
tables={t['name']:t for t in catalog['tables']}
assert len(tables)==40 and sum(len(t['columns']) for t in tables.values())==310
assert sum(len(t['indexes']) for t in tables.values())==107
foreign=[(t['name'],f) for t in tables.values() for f in t['foreign_keys']]
assert len(foreign)==3
for name,digest in catalog['source_files_sha256'].items():
    assert hashlib.sha256((ROOT/name).read_bytes()).hexdigest()==digest, 'delivery source anchor changed: '+name
dictionary=(DELIVERY/'DATABASE-DICTIONARY.md').read_text()
assert set(re.findall(r'^## ([a-z_]+)$',dictionary,re.M))==set(tables)
assert sum(1 for line in dictionary.splitlines() if re.match(r'^\| `[^`]+` \| `[^`]+` \| (是|否) \|',line))==310
db=(DELIVERY/'03-database.md').read_text()
for name in tables:assert re.search(r'\b'+re.escape(name)+r'\b',db), 'unexplained table: '+name
relationship_count=0
for parent,cardinality,child,label in re.findall(r'^\s*(\w+) o\|\.\.(o[|{]) (\w+) : (\w+)\s*$',db,re.M):
    parent,child=parent.lower(),child.lower()
    assert parent in tables and child in tables, 'unknown ER table'
    field='upload_id' if label=='upload_id_to_numeric_id' else label
    assert field in {c['column_name'] for c in tables[child]['columns']}, 'unknown ER field: '+child+'.'+field
    unique=any(i['unique'] and [c['name'] for c in i['columns']]==[field] for i in tables[child]['indexes'])
    assert cardinality==('o|' if unique else 'o{'), 'ER cardinality differs from actual uniqueness: '+child+'.'+field
    relationship_count+=1
assert relationship_count>=40, 'logical ER inventory incomplete'
for _,f in foreign:
    for column in f['columns']:assert column in dictionary
    assert f['name'] in (DELIVERY/'assets/storage-foreign-keys.svg').read_text()
    assert f['on_update']=='RESTRICT' and f['on_delete']=='RESTRICT'
for name in ('architecture.svg','storage-foreign-keys.svg'):
    svg=E.parse(DELIVERY/'assets'/name).getroot()
    assert svg.attrib['viewBox']=='0 0 1600 1080'
    for node in svg.iter():
        if node.tag.endswith(('polyline','polygon')):
            for point in node.attrib['points'].split():
                x,y=map(float,point.split(','));assert 0<=x<=1600 and 0<=y<=1080
for path in [*DELIVERY.glob('*.md'),ROOT/'docs/remediation/G10-ACCEPTANCE.md']:
    for target in re.findall(r'\]\(([^)]+)\)',path.read_text()):
        if '://' not in target and not target.startswith('#'):
            assert (path.parent/target.split('#')[0]).exists(), 'missing local reference: '+str(path)+' '+target
api=(DELIVERY/'05-rest-api.md').read_text()
operations=re.findall(r'^\| (GET|POST|PUT|DELETE) (\S+) \| ([^|\n]+) \| ([^\n]+) \|$',api,re.M)
keys=[(method,path) for method,path,_,_ in operations]
routes=json.loads((DELIVERY/'data/routes.json').read_text())
assert len(keys)==len(set(keys)), 'duplicate REST operation rows'
assert set(keys)=={(r['method'],r['path']) for r in routes}, 'REST operation rows differ from actual route inventory'
assert all(request.strip() and response.strip() for _,_,request,response in operations)
anchors=json.loads((DELIVERY/'data/api-source-anchors.json').read_text())
visible=subprocess.check_output(['git','ls-files','--cached','--others','--exclude-standard','--','cloudnest_go'],cwd=ROOT,text=True).splitlines()
selected=[name for name in visible if name.endswith('.go') and not name.endswith('_test.go')]+['cloudnest_go/go.mod','cloudnest_go/go.sum']
assert anchors['count']==len(anchors['sha256'])
assert set(selected)==set(anchors['sha256']), 'API source selection changed; review new/deleted files'
for name,digest in anchors['sha256'].items():
    assert hashlib.sha256((ROOT/name).read_bytes()).hexdigest()==digest, 'API source changed; review contract: '+name
print(f'Delivery structures verified: {len(tables)} tables, 310 columns, 107 indexes, 3 physical keys, {relationship_count} logical ER links; source anchors and SVG bounds match.')
print(f'REST inventory verified: {len(keys)} unique operation rows, request/response descriptions and {len(selected)} unchanged source inputs.')
print('This does not certify API bodies, semantic quality, complete final materials or unexecuted deployment scenarios.')
