from PIL import Image,ImageDraw
from pathlib import Path
import struct,subprocess
S=512
im=Image.new('RGBA',(S,S));d=ImageDraw.Draw(im)
d.rounded_rectangle((18,18,494,494),radius=112,fill='#246ee3')
d.rounded_rectangle((82,219,430,414),radius=42,fill='white')
for j in range(3):
 for i in range(6):
  d.rounded_rectangle((109+49*i,244+40*j,145+49*i,271+40*j),radius=6,fill='#246ee3')
d.rounded_rectangle((164,366,348,390),radius=9,fill='#246ee3')
d.line([(106,167),(192,121),(255,161),(386,81)],fill='white',width=25,joint='curve');d.ellipse((374,69,398,93),fill='white')
im.save('app.ico',sizes=[(16,16),(24,24),(32,32),(48,48),(64,64),(128,128),(256,256)])
ico=Path('app.ico').read_bytes();count=struct.unpack_from('<H',ico,4)[0];group=bytearray(ico[:6]);data={}
for j in range(count):
 entry=ico[6+j*16:22+j*16];size,off=struct.unpack_from('<II',entry,8);data[j+1]=ico[off:off+size];group+=entry[:12]+struct.pack('<H',j+1)
manifest=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?><assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><assemblyIdentity version="1.4.0.0" processorArchitecture="amd64" name="WPMMonitor" type="win32"/><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware><dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness></windowsSettings></application></assembly>'''
tree={3:{i:{1033:v} for i,v in data.items()},14:{101:{1033:bytes(group)}},24:{1:{1033:manifest}}}
b=bytearray();fix=[]
def alloc(n):
 off=len(b);b.extend(b'\0'*n);return off
def directory(tree):
 off=alloc(16+8*len(tree));struct.pack_into('<H',b,off+14,len(tree))
 for j,(key,val) in enumerate(sorted(tree.items())):
  if isinstance(val,dict): dest=directory(val)|0x80000000
  else:
   dest=alloc(16);payload=alloc(len(val));b[payload:payload+len(val)]=val
   if len(b)%4:alloc(4-len(b)%4)
   struct.pack_into('<IIII',b,dest,0,len(val),0,0);fix.append((dest,payload))
  struct.pack_into('<II',b,off+16+8*j,key,dest)
 return off
directory(tree)
lines=['.section .rsrc,"dr"','.balign 4','base:'];last=0
for pos,payload in sorted(fix):
 if pos>last:lines.append('.byte '+','.join(str(x) for x in b[last:pos]))
 lines.append(f'.rva base+{payload}');last=pos+4
if last<len(b):lines.append('.byte '+','.join(str(x) for x in b[last:]))
Path('resource.s.tmp').write_text('\n'.join(lines)+'\n');subprocess.run(['clang','--target=x86_64-w64-windows-gnu','-x','assembler','-c','resource.s.tmp','-o','resource_windows_amd64.syso'],check=True);Path('resource.s.tmp').unlink()
