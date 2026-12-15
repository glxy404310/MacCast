import subprocess as sp,sys,hashlib,urllib.request,re,os
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
s=sp.check_output(['tar.exe','-xOf','cache/ucrt64.db']).decode()
db={}
for e in s.split('%FILENAME%\n')[1:]:
 d={k:v.strip() for k,v in re.findall(r'%([A-Z0-9]+)%\n(.*?)\n\n','%FILENAME%\n'+e+'\n\n',re.S)}
 db[d['NAME'].replace('mingw-w64-ucrt-x86_64-','')]=d
names=[]
def add(n,rec=False):
 if n in names:return
 if n not in db: print("missing",n);return
 names.append(n)
 if rec:
  for i in db[n].get('DEPENDS','').splitlines():add(re.split('[<=>]',i)[0].replace('mingw-w64-ucrt-x86_64-',''),True)
def fetch(n):
 d=db[n]; f=d['FILENAME']; p=Path('cache')/f
 if Path('cache',n+'.ok').exists():return
 for server in ['mirrors.ustc.edu.cn/msys2','mirrors.tuna.tsinghua.edu.cn/msys2','mirrors.aliyun.com/msys2','repo.msys2.org']:
  try:
   if not p.exists() or hashlib.sha256(p.read_bytes()).hexdigest()!=d['SHA256SUM']:
    urllib.request.urlretrieve('https://'+server+'/mingw/ucrt64/'+f,p)
   assert hashlib.sha256(p.read_bytes()).hexdigest()==d['SHA256SUM']
   sp.run(['tar.exe','-xf',str(p),'ucrt64'],check=True,stderr=sp.PIPE)
   Path('cache',n+'.ok').touch();print('OK',n,flush=True);return
  except Exception as ex:print(n,server,str(ex)[:100],getattr(ex,'stderr',b'')[:150],flush=True)
 print("FAILED",n,flush=True)
if __name__=='__main__':
 import socket
 socket.setdefaulttimeout(35)
 for n in sys.argv[1:]:add(n.lstrip('+'),n.startswith('+'))
 print(len(names),int(sum(int(db[n]['CSIZE']) for n in names)/1e6),flush=True)
 with ThreadPoolExecutor(9) as pool:list(pool.map(fetch,names))
