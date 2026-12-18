"""Pack native ICNS and Windows amd64/arm64 COFF resources using only the standard library."""
from pathlib import Path
from struct import pack, pack_into
import plistlib

root = Path('bin')
icons = root / 'Watch.iconset'
def png(size, retina=False):
    suffix = '@2x' if retina else ''
    return (icons / f'icon_{size}x{size}{suffix}.png').read_bytes()

def chunk(kind, data):
    return kind.encode() + pack('>I', len(data)+8) + data

types = [(16,'icp4','ic11'),(32,'icp5','ic12'),(128,'ic07','ic13'),
         (256,'ic08','ic14'),(512,'ic09','ic10')]
data = b''.join(chunk(a,png(n))+chunk(b,png(n,True)) for n,a,b in types)
(root/'Watch.icns').write_bytes(chunk('icns',data))

def align(b):
    return b + bytes(-len(b)%4)

def wide(s):
    return (s+'\0').encode('utf-16le')

def block(name, value=b'', children=b''):
    text = isinstance(value,str)
    raw = wide(value) if text else value
    length = len(raw)//2 if text else len(raw)
    body = align(pack('<HHH',0,length,int(text or not raw))+wide(name))+raw
    if children:
        body = align(body)+children
    return pack('<H',len(body))+body[2:]

version = plistlib.loads(Path('cmd/desktop/Info.plist').read_bytes())['CFBundleShortVersionString']
major,minor,patch = map(int,version.split('.'))
v = (major<<16 | minor,patch<<16)
fixed = pack('<13I',0xFEEF04BD,65536,*v,*v,63,0,0x40004,1,0,0,0)
strings = dict(ProductName='OCI Watch',FileDescription='OCI Watch',FileVersion=version,ProductVersion=version)
table = block('040904B0',children=b''.join(align(block(k,v)) for k,v in strings.items()))
info = block('VS_VERSION_INFO',fixed,align(block('StringFileInfo',children=table))+
             block('VarFileInfo',children=block('Translation',pack('<HH',1033,1200))))
images = {n:png(n) for n in (16,32,128,256)}
group = pack('<HHH',0,1,len(images))
for size,image in images.items():
    group += pack('<BBBBHHIH',size%256,size%256,0,0,1,32,len(image),size)

# The Go PE linker resolves one IMAGE_REL_AMD64_ADDR32NB per data entry.
section = bytearray()
relocations = []
def directory(entries):
    start = len(section)
    section.extend(pack('<IIHHHH',0,0,0,0,0,len(entries))+bytes(8*len(entries)))
    for i,(key,value) in enumerate(sorted(entries.items())):
        if isinstance(value,dict):
            offset = directory(value) | 0x80000000
        else:
            offset = len(section)
            relocations.append(pack('<IIH',offset,0,3))
            section.extend(pack('<IIII',offset+16,len(value),0,0)+align(value))
        pack_into('<II',section,start+16+8*i,key,offset)
    return start

directory({3:{k:{1033:v} for k,v in images.items()},14:{1:{1033:group}},16:{1:{1033:info}}})
relocs = b''.join(relocations)
header = pack('<HHIIIHH',0x8664,1,0,60+len(section)+len(relocs),1,0,0)
desc = pack('<8sIIIIIIHHI',b'.rsrc',0,0,len(section),60,60+len(section),0,len(relocations),0,0x40000040)
symbol = pack('<8sIHHBBI',b'.rsrc',0,1,0,3,0,4)
for arch,machine,kind in [('amd64',0x8664,3),('arm64',0xaa64,2)]:
    data = bytearray(header+desc+section+relocs+symbol)
    pack_into('<H',data,0,machine)
    for i in range(len(relocations)):
        pack_into('<H',data,60+len(section)+10*i+8,kind)
    Path(f'cmd/desktop/resources_windows_{arch}.syso').write_bytes(data)
