"""Rebuild bundled dependency notices from the pinned local installations."""
import json
import re
import subprocess
from pathlib import Path

cache = Path(subprocess.check_output(['go', 'env', 'GOMODCACHE'], text=True).strip())
entries = [('Go', Path(subprocess.check_output(['go','env','GOROOT'],text=True).strip()))]
for name, version in re.findall(r'^\s+(\S+) (v\S+)', Path('go.mod').read_text(), re.M):
    entries.append((name+' '+version, cache/(name+'@'+version)))
modules = Path('cmd/desktop/frontend/node_modules')
for name in ['react','react-dom','scheduler']:
    folder = modules/name if name!='scheduler' else (modules/'react-dom').resolve().parent/name
    entries.append((name+' '+json.loads((folder/'package.json').read_text())['version'],folder))
parts = []
for name, folder in entries:
    files = sorted(f for f in folder.glob('*') if f.is_file() and f.stem.lower() in ('license','notice','copying'))
    if not files:
        raise SystemExit('Missing license: '+name)
    for f in files:
        parts.append(name+' / '+f.name+'\n\n'+f.read_text().strip())
Path('cmd/desktop/frontend/dist/THIRD_PARTY_NOTICES.txt').write_text('\n\n-------\n\n'.join(parts)+'\n')
