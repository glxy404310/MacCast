from pathlib import Path as P
import os,plistlib,struct,zipfile,shutil,subprocess,hashlib
from packages import db
out=P(os.environ.get('MC_OUTPUT','../outputs'));out.mkdir(exist_ok=True)
win=out/'MacCast-Windows';win.mkdir(exist_ok=True)
for f in ['MacCast.exe','Link.exe']:shutil.copy2(P('stage')/f,win/f)
shutil.copytree('stage/engine',win/'engine',dirs_exist_ok=True,ignore=shutil.ignore_patterns('gst-launch*.exe','gst-inspect*.exe'))
lic=win/'licenses';lic.mkdir(exist_ok=True)
shutil.copytree('ucrt64/share/licenses',lic/'msys2',dirs_exist_ok=True)
shutil.copy2('UxPlay-master/LICENSE',lic/'GPL-3.0.txt')
gopath=P(subprocess.check_output(['go','env','GOPATH']).decode().strip())
shutil.copy2(P(subprocess.check_output(['go','env','GOROOT']).decode().strip())/'LICENSE',lic/'Go.txt')
shutil.copyfile(gopath/'pkg/mod/github.com/ebitengine/purego@v0.9.1/LICENSE',lic/'purego.txt')
records=[]
for f in sorted(P('cache').glob('*.ok')):
 d=db[f.stem]
 records.append('  '.join([f.stem,d['VERSION'],d.get('LICENSE','').replace('\n',' '),d.get('URL',''),'https://repo.msys2.org/mingw/ucrt64/'+d['FILENAME'],d['SHA256SUM']]))
(lic/'packages.txt').write_text('MSYS2 UCRT64 build environment (includes build-only packages). Package source recipes: https://github.com/msys2/MINGW-packages\n'+'\n'.join(records),encoding='utf8')
(lic/'NOTICE.txt').write_text('MacCast Windows and Mac helper 0.5.6. MacCast source and UxPlay adaptations released under GPL v3. Based on https://github.com/FDH2/UxPlay (1.74 experimental). Modifications render decoded BGRx frames into a native child HWND via appsink and GDI, expose status and PIN events, and add a synthetic video test. The paired input channel is an independent implementation. MacCast-Source-0.5.6.zip includes the original UxPlay tree, patch builder and project sources. MSYS2 runtime libraries (including GStreamer, FFmpeg, libplist, OpenSSL, GLib) retain their own licenses. See packages.txt and msys2/. Go and purego copyright notices are included. No Apple or Microsoft affiliation.\n',encoding='utf8')
app=P('MacCast.app/Contents')
(app/'Resources').mkdir(exist_ok=True)
shutil.copy2('src/Info.plist',app/'Info.plist')
shutil.copy2('src/MacCast.icns',app/'Resources/MacCast.icns')
for f in ['Go.txt','purego.txt','GPL-3.0.txt']:shutil.copyfile(lic/f,app/'Resources'/f)
subprocess.run([os.environ.get('RCODESIGN','rcodesign'),'sign','MacCast.app'],check=True)
with zipfile.ZipFile(out/'MacCast-M4-0.5.6.zip','w',zipfile.ZIP_DEFLATED) as z:
 for f in app.rglob('*'):
  if f.is_file():
   zi=zipfile.ZipInfo.from_file(f,f.as_posix());zi.create_system=3
   zi.external_attr=((0o100755 if f.name in ('MacCast','MacCastLid') else 0o100644)<<16)
   z.writestr(zi,f.read_bytes(),compress_type=zipfile.ZIP_DEFLATED)
def verify_binary(z,binary):
 assert z.getinfo(binary).external_attr>>16&0o111
 data=z.read(binary)
 assert struct.unpack_from('<II',data)==(0xfeedfacf,0x100000c)
 pos=32
 for i in range(struct.unpack_from('<I',data,16)[0]):
  cmd,size=struct.unpack_from('<II',data,pos)
  if cmd==29:
   start,n=struct.unpack_from('<II',data,pos+8)
   content=data[start:start+n]
   assert content[:4]==bytes.fromhex("fade0cc0")
   off=struct.unpack_from('>I',content,16)[0]
   cd=content[off:]
   ho,_,special,count,limit=struct.unpack_from('>5I',cd,16)
   pg=1<<cd[39];assert cd[36]==32
   if binary.endswith('/MacCast'):
    assert special>=3
    for slot,name in [(1,'Info.plist'),(3,'_CodeSignature/CodeResources')]:
     assert hashlib.sha256(z.read('MacCast.app/Contents/'+name)).digest()==cd[ho-slot*32:ho-slot*32+32]
   for j in range(count):assert hashlib.sha256(data[j*pg:min((j+1)*pg,limit)]).digest()==cd[ho+j*32:ho+(j+1)*32]
   print(binary,'Mach-O arm64, ad hoc page signatures verified:',count);break
  pos+=size
 else:raise Exception('no code signature')
 return data
with zipfile.ZipFile(out/'MacCast-M4-0.5.6.zip') as z:
 assert z.testzip() is None
 assert plistlib.loads(z.read('MacCast.app/Contents/Info.plist'))['CFBundleExecutable']=='MacCast'
 main=verify_binary(z,'MacCast.app/Contents/MacOS/MacCast')
 helper=verify_binary(z,'MacCast.app/Contents/Resources/MacCastLid')
 digest=hashlib.sha256(helper).hexdigest()
 assert digest.encode('ascii') in main
 resources=plistlib.loads(z.read('MacCast.app/Contents/_CodeSignature/CodeResources'))['files2']
 assert resources['Resources/MacCastLid']['hash2']==hashlib.sha256(helper).digest()
 print('MacCastLid digest verified:',digest)
with zipfile.ZipFile(out/'MacCast-Source-0.5.6.zip','w',zipfile.ZIP_DEFLATED) as z:
 for folder in ['src','UxPlay-master']:
  for f in P(folder).rglob('*'):
   if f.is_file() and '__pycache__' not in f.parts:z.write(f)
 for f in ['guide.txt','packages.py','build.ps1','cache/ucrt64.db','smoke.py','BUILD.md']:z.write(f)
 z.write(lic/'packages.txt','packages.txt');z.write(lic/'GPL-3.0.txt','LICENSE')
 z.write(lic/'NOTICE.txt','NOTICE.txt')
 if P('qa03/Check.cs').exists():z.write('qa03/Check.cs')
(out/'使用说明.txt').write_text(P('guide.txt').read_text(encoding='utf8'),encoding='utf-8-sig')
print('Windows files',len(list(win.rglob('*'))))

