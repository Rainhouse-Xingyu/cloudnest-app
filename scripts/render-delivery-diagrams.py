#!/usr/bin/env python3
"""Render code-native SVG diagrams for CloudNest's implementation documents."""
from pathlib import Path
import xml.etree.ElementTree as E
import math
import sys

OUT = Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).resolve().parents[1] / 'docs/delivery/assets'
OUT.mkdir(parents=True, exist_ok=True)
NS = 'http://www.w3.org/2000/svg'
E.register_namespace('', NS)


def element(parent, tag, **attrs):
    return E.SubElement(parent, '{'+NS+'}'+tag, {k.replace('_','-'):str(v) for k,v in attrs.items()})


def text(parent, x, y, value, size=18, color='#24364b', weight=400):
    t = element(parent,'text',x=x,y=y,fill=color,font_size=size,font_weight=weight)
    t.text=value


def canvas(title, subtitle):
    root=E.Element('{'+NS+'}svg',{'viewBox':'0 0 1600 1080','width':'1600','height':'1080','role':'img','aria-label':title})
    element(root,'rect',width=1600,height=1080,fill='#f8fafc')
    style=element(root,'style');style.text='text{font-family:"PingFang SC","Noto Sans CJK SC",Arial,sans-serif}'
    defs=element(root,'defs')
    for color in ('#3064a5','#ae5639'):
        marker=element(defs,'marker',id='arrow'+color[1:],viewBox='0 0 10 10',refX=9,refY=5,markerWidth=8,markerHeight=8,orient='auto-start-reverse')
        element(marker,'path',d='M0 0 L10 5 L0 10 Z',fill=color)
    text(root,55,45,title,30,weight=650)
    text(root,55,75,subtitle,17,color='#52657c')
    return root


def edge(root, points, color='#3064a5', arrow=True):
    element(root,'polyline',points=' '.join(f'{x},{y}' for x,y in points),fill='none',stroke=color,stroke_width=3)
    if arrow:
        x,y=points[-1];px,py=points[-2];length=math.hypot(x-px,y-py);ux,uy=(x-px)/length,(y-py)/length
        bx,by=x-14*ux,y-14*uy
        element(root,'polygon',points=f'{x},{y} {bx-7*uy},{by+7*ux} {bx+7*uy},{by-7*ux}',fill=color)


def node(root,x,y,w,h,title,lines,fill='#ffffff',size=18):
    element(root,'rect',x=x,y=y,width=w,height=h,rx=14,fill=fill,stroke='#9aaec4',stroke_width=1.8)
    text(root,x+20,y+36,title,23,weight=650)
    for i,line in enumerate(lines):text(root,x+20,y+68+i*25,line,size)


root=canvas('CloudNest 系统总体架构','实现范围：分层单体 + 独立 Agent；持久任务进入 MySQL，不将 Redis 当作可靠执行队列。')
element(root,'rect',x=40,y=340,width=1000,height=350,rx=20,fill='#eaf1fa',stroke='#3064a5',stroke_width=2)
text(root,600,371,'Go 服务进程',24,weight=600)
text(root,600,397,'HTTP API 与两个后台 worker',17)
edge(root,[(275,265),(275,410)])
text(root,290,315,'HTTPS',17)
edge(root,[(795,265),(795,310),(460,310),(460,410)])
text(root,580,298,'匿名分享协议',17)
edge(root,[(540,690),(540,755)],arrow=False)
edge(root,[(175,755),(925,755)],arrow=False)
for x in (175,425,675,925):edge(root,[(x,755),(x,820)])
text(root,250,735,'元数据 / 文件 / 会话限流 / 受限模型调用',17)
edge(root,[(1160,640),(1090,640),(1090,675),(520,675),(520,500),(500,500)])
text(root,590,653,'Agent 主动 HTTPS：领取 / ACK / 心跳',17)
for a,b in ((265,310),(455,555),(725,865)):edge(root,[(1350,a),(1350,b)],'#ae5639')
text(root,1370,292,'映射访问',16,color='#ae5639')
text(root,1370,510,'隧道载荷',16,color='#ae5639')
text(root,1370,805,'本地上游',16,color='#ae5639')
node(root,60,105,430,160,'macOS 客户端',['原生 SwiftUI / AppKit','Core：API · 状态 · 传输队列','Keychain / 任务检查点'])
node(root,580,105,430,160,'匿名分享接收',['独立匿名网络会话','来源确认 · 提取码 · 流式保存'])
node(root,1160,105,380,160,'远程访问者',['浏览器 / 远程客户端','TCP / HTTP / HTTPS'])
node(root,80,410,420,190,'HTTP API',['Gin 中间件与鉴权','Handler → Service → Repository','资源级权限 · 事务审计','上传 / 下载 / AI / FRP 管理'])
node(root,560,410,430,190,'持久任务 worker',['AI 索引：租约 / 重试 / 代次','临时对象：登记 / 回收','通过 MySQL 事务入队与领取','与 HTTP 生命周期共同退出'])
node(root,1160,310,380,145,'官方 frps',['独立服务与服务器身份','认证 / 端口 / 虚拟主机路由'])
node(root,1160,555,380,170,'Go Agent + 官方 frpc',['独立设备凭据 / 配置版本','持久命令回执 / 子进程监督','白名单操作，禁止任意 shell'])
node(root,1160,865,380,110,'设备本地服务',['按已授权映射访问'])
for x,title,lines in [(60,'MySQL',['业务元数据 / ACL','索引块 / 命令账本','迁移 / 审计 / 配额']),(310,'Redis',['JWT 会话登记','限流计数','不承载持久命令队列']),(560,'对象与临时卷',['不可变物理对象','登记 / 缩略图缓存','读取租约与受控回收']),(810,'Ollama',['独立 Embedding','视觉 / OCR / 摘要','本机或受控端点'])]:
    node(root,x,820,230,150,title,lines,size=17)
text(root,60,1022,'蓝线：管理与依赖关系；红线：隧道载荷方向。frpc 到 frps 的连接由设备侧建立。',18)
text(root,60,1051,'对象租约是保留机制；业务授权仍在每次资源操作核验。图不表示每个端点均访问所有依赖。',17,color='#52657c')
E.ElementTree(root).write(OUT/'architecture.svg',encoding='utf-8',xml_declaration=True)

root=canvas('CloudNest 已落地的三条物理外键','一次性空库经正式版本化初始化后实测：40 张表 / 310 列 / 3 条物理外键；完整逻辑 ER 另见数据库设计。')
edge(root,[(295,370),(295,540),(580,540)])
text(root,320,513,'cn_file_storage_v1',18)
text(root,320,567,'N:0..1 · RESTRICT / RESTRICT',17)
edge(root,[(1305,370),(1305,540),(1020,540)])
text(root,1040,513,'cn_version_storage_v1',18)
text(root,1040,567,'N:1 · RESTRICT / RESTRICT',17)
edge(root,[(800,790),(800,650)])
text(root,830,708,'fk_storage_read_lease_storage',18)
text(root,830,738,'N:1 · RESTRICT / RESTRICT',17)
node(root,80,140,430,230,'file（逻辑文件）',['id  PK','user_id / parent_id / workspace_id','storage_id  nullable FK','生成列 + 活动名称唯一约束'])
node(root,1090,140,430,230,'file_version（历史版本）',['id PK / (file_id, version) UNIQUE','storage_id  NOT NULL FK','source_verified / create_user','显式历史保留，不自动清空'])
node(root,580,430,440,220,'storage（物理对象）',['id PK / file_hash UNIQUE','file_size / file_path / state','managed_root / managed_path','内容身份与保留 / 回收状态'])
node(root,580,790,440,180,'storage_read_lease',['token PK','storage_id  NOT NULL FK','expires_at；保留不代表读取授权'])
text(root,60,1022,'箭头指向被引用表；标签依次给出 UPDATE / DELETE 规则。其余关联由应用事务和查询维护。',18)
text(root,60,1051,'38 张冻结业务表不是最终总表数；还包括两个迁移账本。历史目录未被当作当前生产结构。',17,color='#52657c')
E.ElementTree(root).write(OUT/'storage-foreign-keys.svg',encoding='utf-8',xml_declaration=True)
print(OUT)
