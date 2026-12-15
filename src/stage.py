import os,shutil,subprocess as sp,re,sys
from pathlib import Path as P
u=P('ucrt64')
b=u/'bin'
target=P('stage/engine')
target.mkdir(parents=True,exist_ok=True)
plugins='coreelements level app playback typefindfunctions videoconvertscale videoparsersbad videofilter d3d11 libav autodetect audioconvert audioresample audioparsers volume wasapi wasapi2 directsound videotestsrc audiotestsrc jpeg'.replace('\u200b','').split()
sources=[P('obj/uxplay.exe')]+[u/'lib/gstreamer-1.0'/('libgst'+p+'.dll') for p in plugins]
if 'test' in sys.argv:sources.extend([b/'gst-inspect-1.0.exe',b/'gst-launch-1.0.exe'])
done=set()
missing=set()
while sources:
 f=sources.pop()
 if f.name.lower() in done:continue
 if not f.exists():missing.add(f.name);continue
 done.add(f.name.lower())
 sub=target/'plugins' if f.parent.name=='gstreamer-1.0' else target
 sub.mkdir(exist_ok=True)
 shutil.copyfile(f,sub/f.name)
 deps=re.findall(r'DLL Name: (\S+)',sp.check_output([str(b/'objdump.exe'),'-p',str(f)]).decode(errors='replace'))
 for dll in deps:
  if (b/dll).exists():sources.append(b/dll)
  elif not (P('C:/Windows/System32')/dll).exists() and not dll.startswith(('api-ms','ext-ms')):missing.add(dll)
print('missing',sorted(missing),'count',len(done))

