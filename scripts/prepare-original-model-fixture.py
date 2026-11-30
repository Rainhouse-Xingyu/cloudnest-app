#!/usr/bin/env python3
"""Build an unchanged original initializer with a guarded private entrypoint."""
import argparse
import hashlib
import json
import subprocess
import tarfile
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--directory', required=True, type=Path)
arguments = parser.parse_args()
work = arguments.directory.resolve()
if not work.is_dir() or any(work.iterdir()):
    parser.error('--directory must be an existing empty private test directory')
repo = Path(__file__).resolve().parents[1]
revision = 'cbad48baded392fd214150545c5ef861cecc030d'
archive = work / 'original.tar'
with archive.open('xb') as output:
    subprocess.run(['git', 'archive', revision, 'cloudnest_go'], cwd=repo, stdout=output, check=True)


def sha(path):
    digest = hashlib.sha256()
    with path.open('rb') as source:
        for block in iter(lambda: source.read(65536), b''):
            digest.update(block)
    return digest.hexdigest()


if sha(archive) != 'a0873005501b35c63ecc77cc9fc5228eb7cc2c24917d9e77dc23fcaf77f0a5a2':
    raise RuntimeError('original archive differs from reviewed source')
source = work / 'source'
source.mkdir(mode=0o700)
with tarfile.open(archive) as package:
    members = package.getmembers()
    if sum(member.size for member in members) > 512 << 20:
        raise RuntimeError('oversized fixture archive')
    for member in members:
        path = Path(member.name)
        if path.is_absolute() or '..' in path.parts or not (member.isfile() or member.isdir()) or member.size > 64 << 20:
            raise RuntimeError('unsafe fixture archive entry')
    package.extractall(source)
initializer = source / 'cloudnest_go/internal/store/mysql.go'
if sha(initializer) != '7a5e687f678cc1118ba73cb3091b5047b815737d53f10c713991aa60b3610cac':
    raise RuntimeError('original initializer differs from reviewed source')
entry = source / 'cloudnest_go/cmd/private-schema-fixture'
entry.mkdir()
helper = '''package main
import (
 "fmt"
 "net"
 "os"
 "cloudenest_go/internal/config"
 "cloudenest_go/internal/store"
 driver "github.com/go-sql-driver/mysql"
)
func main(){
 dsn:=os.Getenv("MYSQL_DSN")
 parsed,err:=driver.ParseDSN(dsn)
 if err!=nil { panic("invalid fixture DSN") }
 host,_,err:=net.SplitHostPort(parsed.Addr)
 if err!=nil || host!="127.0.0.1" || parsed.Net!="tcp" || parsed.DBName!="cloudnest_test" || parsed.User!="cloudnest_test" || os.Getenv("CLOUDNEST_TEST_DISPOSABLE")!="1" { panic("refusing non-disposable schema initialization") }
 // Original initializer only: no SeedAdminUser, loadEnv, HTTP or workers.
 db,err:=store.NewMySQL(config.Config{MySQLDSN:dsn})
 if err!=nil { panic(err) }
 connection,err:=db.DB();if err!=nil {panic(err)}
 if err:=connection.Close();err!=nil {panic(err)}
 fmt.Println("private original schema initialization completed")
}
'''
(entry / 'main.go').write_text(helper)
binary = work / 'cloudnest-before'
subprocess.run(['go', 'build', '-race', '-trimpath', '-buildvcs=false', '-o', str(binary), './cmd/private-schema-fixture'], cwd=source / 'cloudnest_go', check=True)
manifest = dict(before_commit=revision, before_archive_sha256=sha(archive),
                before_binary_sha256=sha(binary), fixture_entrypoint_sha256=sha(entry / 'main.go'),
                original_initializer_sha256=sha(initializer),
                go_version=subprocess.check_output(['go', 'version'], text=True).strip(),
                note='Unchanged original NewMySQL only; no old main/default admin/HTTP/env/Redis/workers.')
(work / 'manifest.json').write_text(json.dumps(manifest, indent=2) + '\n')
print(json.dumps(manifest))
