"""Check the resource directory of a linked Windows GUI executable."""
import sys
import plistlib
from pathlib import Path
from struct import unpack_from

data = Path(sys.argv[1]).read_bytes()
def read(fmt, offset):
    return unpack_from('<'+fmt,data,offset)

pe, = read('I',60)
assert data[pe:pe+4] == b'PE\0\0'
machine,count = read('HH',pe+4)
assert machine == (0xaa64 if sys.argv[1].endswith('-arm64.exe') else 0x8664) and read('H',pe+24+68)==(2,)
section = pe+24+read('H',pe+20)[0]
rva,size = read('II',pe+24+112+16)
for i in range(count):
    name,_,start,length,base = read('8sIIII',section+40*i)
    if name.rstrip(b'\0') == b'.rsrc':
        assert rva==start and 0<size<=length
        break
else:
    raise ValueError('Missing resources')

def entries(offset):
    named,ids = read('HH',base+offset+12)
    assert named==0
    result = {}
    for i in range(ids):
        key,target = read('II',base+offset+16+8*i)
        if target & 0x80000000:
            result[key] = entries(target & 0x7fffffff)
        else:
            address,n = read('II',base+target)
            assert rva<=address<address+n<=rva+size
            result[key] = data[base+address-rva:base+address-rva+n]
    return result

res = entries(0)
assert res[14][1][1033][:6] == b'\0\0\1\0\4\0'
for n in (16,32,128,256):
    assert res[3][n][1033] == Path(f'bin/Watch.iconset/icon_{n}x{n}.png').read_bytes()
assert 'OCI Watch'.encode('utf-16le') in res[16][1][1033]
version = plistlib.loads(Path('cmd/desktop/Info.plist').read_bytes())['CFBundleShortVersionString']
assert version.encode('utf-16le') in res[16][1][1033]
print('Windows GUI, icon group, PNG resources and version verified')
