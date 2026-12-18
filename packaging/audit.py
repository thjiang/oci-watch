"""Check candidate source files or unpacked executables without logging matches."""
import os
import re
import subprocess
import sys
from pathlib import Path

rules = {
    'OCI identifier': rb'(?i)ocid1\.[a-z0-9_-]+\.[a-z0-9-]+\.[a-z0-9.-]*\.[a-z0-9_-]{20,}',
    'private key': rb'-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----\s+[A-Za-z0-9+/]{30}',
    'SSH public key': rb'(?:ssh-(?:rsa|ed25519)|ecdsa-\S+)\s+AAAA[\w+/]{25}',
    'fingerprint': rb'(?i)(?:[0-9a-f]{2}:){15}[0-9a-f]{2}',
    'local path': rb'(?i)(?:/Users/|/home/|[A-Z]:\\+Users\\+)[\w.-]+[/\\]',
    'token': rb'(?:gh[pousr]_|github_pat_)[a-zA-Z0-9_]{30,}',
}
patterns = {k:re.compile(v) for k,v in rules.items()}
paths = sys.argv[1:] or os.fsdecode(subprocess.check_output(
    ['git','ls-files','-co','--exclude-standard','-z'])).strip('\0').split('\0')
failed = False
for file in paths:
    path = Path(file)
    if path.is_symlink() or (not sys.argv[1:] and (path.parts[0] in {'config','bin','.oci','.local-git','history'} or
        path.suffix in {'.pem','.key','.pub','.ndjson','.pending','.log','.pfx','.p12'} or path.name.startswith('.env'))):
        print('Unexpected file:',path)
        failed = True
        continue
    raw = path.read_bytes()
    for data in ([raw,raw.replace(b'\0',b'')] if b'\0' in raw else [raw]):
        for name,pattern in patterns.items():
            if pattern.search(data):
                print(path,name)
                failed = True
print('Checked',len(paths),'files')
sys.exit(int(failed))
