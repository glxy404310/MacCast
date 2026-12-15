import socket,struct,os,subprocess,time
from pathlib import Path
d=Path('../outputs/MacCast-Windows/engine').resolve()
temp=Path('run').resolve()
os.environ.update(GST_PLUGIN_SYSTEM_PATH_1_0=str(d/'plugins'),GST_PLUGIN_PATH_1_0='',GST_REGISTRY_1_0=str(temp/'final.bin'),GST_REGISTRY_FORK='no')
p=subprocess.Popen([str(d/'uxplay.exe'),'-rc','empty','-n','MacCast-Test','-nh','-pin','-key','air.key','-reg','air.reg','-nofreeze','-s','1920x1080@60','-fps','30','-avdec','-vsync','no','-vs','appsink','-as','wasapi2sink'],cwd=temp,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,creationflags=subprocess.CREATE_NO_WINDOW)
try:
 time.sleep(3)
 print("process running",p.poll() is None)
 s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.settimeout(.7)
 if 'MC_TEST_IP' in os.environ:
  ip=os.getenv('MC_TEST_IP');s.bind((ip,0));s.setsockopt(socket.IPPROTO_IP,socket.IP_MULTICAST_IF,socket.inet_aton(ip))
 name=b''.join(bytes([len(part)])+part for part in b'MacCast-Test._airplay._tcp.local'.split(b'.'))+b'\x00'
 q=struct.pack('!6H',0,0,1,0,0,0)+name+struct.pack('!HH',33,0x8001)
 for i in range(4):
  s.setsockopt(socket.IPPROTO_IP,socket.IP_MULTICAST_TTL,1);s.sendto(q,('224.0.0.251',5353))
  try:
   data,source=s.recvfrom(4096);print('response',len(data),data[:29])
   if b'MacCast-Test' in data and struct.unpack_from('!H',data,6)[0]>0:print('own AirPlay SRV query success');break
  except socket.timeout:pass
 else: print('no local SRV reply')
finally:
 if p.poll() is None:p.terminate()
 o=p.communicate()[0]
 print('server ready',b'MC:READY' in o,'gst error',b'ERROR' in o)


