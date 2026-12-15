using System;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading;
using System.Windows.Forms;

// Core Audio on the sender is normalised to signed 16-bit stereo PCM.
sealed class Speaker:IDisposable{
 [StructLayout(LayoutKind.Sequential,Pack=2)] struct Format{
  public ushort tag,channels; public uint rate,bytesPerSec;public ushort align,bits,extra;
 }
 [DllImport("winmm.dll")] static extern int waveOutOpen(out IntPtr h,uint device,ref Format fmt,IntPtr cb,IntPtr user,uint flags);
 [DllImport("winmm.dll")] static extern int waveOutPrepareHeader(IntPtr h,IntPtr header,uint size);
 [DllImport("winmm.dll")] static extern int waveOutUnprepareHeader(IntPtr h,IntPtr header,uint size);
 [DllImport("winmm.dll")] static extern int waveOutWrite(IntPtr h,IntPtr header,uint size);
 [DllImport("winmm.dll")] static extern int waveOutReset(IntPtr h);
 [DllImport("winmm.dll")] static extern int waveOutClose(IntPtr h);
 const int N=10,Bytes=65536,Header=48;
 IntPtr h;
 IntPtr[] slots=new IntPtr[N];
 bool[] queued=new bool[N];
 int at;
 public bool Ready{get{return h!=IntPtr.Zero;}}
 public Speaker(){
  Format fmt=new Format{tag=1,channels=2,rate=48000,bytesPerSec=192000,align=4,bits=16};
  if(waveOutOpen(out h,0xffffffff,ref fmt,IntPtr.Zero,IntPtr.Zero,0)!=0){h=IntPtr.Zero;return;}
  for(int i=0;i<N;i++){
   IntPtr p=slots[i]=Marshal.AllocHGlobal(Header+Bytes);
   for(int j=0;j<Header;j+=8)Marshal.WriteInt64(p,j,0);
   Marshal.WriteIntPtr(p,IntPtr.Add(p,Header));Marshal.WriteInt32(p,8,Bytes);
   if(waveOutPrepareHeader(h,p,Header)!=0){Dispose();return;}
  }
 }
 public void Add(byte[] data){
  if(!Ready||data.Length>Bytes||data.Length%4!=0)return;
  IntPtr p=slots[at];
  if(queued[at]&&(Marshal.ReadInt32(p,24)&1)==0)return;
  Marshal.Copy(data,0,IntPtr.Add(p,Header),data.Length);
  Marshal.WriteInt32(p,8,data.Length);
  if(waveOutWrite(h,p,Header)==0){queued[at]=true;at=(at+1)%N;}
 }
 public void Dispose(){
  if(!Ready)return;
  waveOutReset(h);
  foreach(IntPtr p in slots)if(p!=IntPtr.Zero){waveOutUnprepareHeader(h,p,Header);Marshal.FreeHGlobal(p);}
  waveOutClose(h);h=IntPtr.Zero;
 }
}

sealed class Shot:IDisposable{
 [DllImport("kernel32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr LoadLibraryExW(string path,IntPtr file,uint flags);
 [DllImport("mcview.dll")]static extern IntPtr mc_open(int kind);
 [DllImport("mcview.dll")]static extern IntPtr mc_next(IntPtr d,byte[] data,int size,out int width,out int height);
 [DllImport("mcview.dll")]static extern int mc_hw(IntPtr image);
 [DllImport("mcview.dll")]static extern int mc_present(IntPtr image,IntPtr wnd,int width,int height);
 [DllImport("mcview.dll")]public static extern void mc_reset();
 [DllImport("user32.dll")]static extern IntPtr WindowFromDC(IntPtr dc);
 [DllImport("mcview.dll")]static extern int mc_draw(IntPtr image,IntPtr dc,int w,int h);
 [DllImport("mcview.dll")]static extern void mc_release(IntPtr image);
 [DllImport("mcview.dll")]static extern void mc_free(IntPtr decoder);
 static Shot(){
  if(LoadLibraryExW(Path.Combine(AppDomain.CurrentDomain.BaseDirectory,"engine","mcview.dll"),IntPtr.Zero,0x1100)==IntPtr.Zero)
   throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
 }
 public sealed class Decoder:IDisposable{
  IntPtr decoder;
  int kind;
  public Shot Decode(int type,byte[] data){
   if(type!=kind||decoder==IntPtr.Zero){Dispose();kind=type;decoder=mc_open(type);}
   int w,h;
   IntPtr p=mc_next(decoder,data,data.Length,out w,out h);
   return p==IntPtr.Zero?null:new Shot{picture=p,hw=mc_hw(p)!=0,Width=w,Height=h,Codec=type=='H'?"H.264":type=='X'?"HEVC":"JPEG"};
  }
  public void Dispose(){if(decoder!=IntPtr.Zero)mc_free(decoder);decoder=IntPtr.Zero;}
 }
 IntPtr picture;
 public int Width,Height;
 public string Codec;
 public bool shown,hw;
 public bool Present(IntPtr window,int w,int h){return hw&&window!=IntPtr.Zero&&mc_present(picture,window,w,h)>0;}
 public bool Draw(Graphics g,int w,int h){
  IntPtr dc=g.GetHdc();
  try{return (hw&&Present(WindowFromDC(dc),w,h))||mc_draw(picture,dc,w,h)!=0;}finally{g.ReleaseHdc(dc);}
 }
 public void Dispose(){if(picture!=IntPtr.Zero)mc_release(picture);picture=IntPtr.Zero;}
}

partial class MacCast{
 bool direct;
 int directFrames,received,baseRx,baseDraw,gpuFrames;
 bool localCursor,overloaded;
 string sourceName="直连";
 void EchoMedia(byte[] data,int epoch){
  if(epoch!=networkEpoch||!direct||closed)return;
  if(!localCursor){localCursor=true;ShowCursorAgain();}
  sourceName=(data[9]==1?"扩展屏":"镜像")+" · 上限 "+data[8];
  Send("rate "+BitConverter.ToInt64(data,0)+" "+(overloaded?"1":"0"));
 }
 Stopwatch metric=new Stopwatch();
 string fps="采样中",codec="";
 void SampleRates(){
  double seconds=metric.Elapsed.TotalSeconds;
  if(!direct||seconds<1)return;
  int total=Volatile.Read(ref received);
  overloaded=panel.Visible&&WindowState!=FormWindowState.Minimized&&total-baseRx>35&&(directFrames-baseDraw)*100<(total-baseRx)*84;
  fps=String.Format("接收 {0:0}  /  绘制 {1:0} FPS",(total-baseRx)/seconds,(directFrames-baseDraw)/seconds);
  baseRx=total;baseDraw=directFrames;metric.Restart();RefreshState();
 }
 int networkEpoch;
 Shot pending;
 int posted;
 void Enqueue(Shot shot,int epoch){
  Shot prev=Interlocked.Exchange(ref pending,shot);
  if(prev!=null)prev.Dispose();
  if(Interlocked.Exchange(ref posted,1)==0)UI(()=>{
   Interlocked.Exchange(ref posted,0);
   Shot next=Interlocked.Exchange(ref pending,null);
   if(next==null)return;
   if(peer==""||epoch!=networkEpoch||closed){next.Dispose();return;}
   DirectFrame(next);
  });
 }
 void DirectFrame(Shot next){
  bool first=!direct;
  if(first){
   Release();Process old=engine;engine=null;Kill(old);
   direct=true;online=false;air=peer;step=pin=fail="";painted=false;stream=true;
   gpuFrames=0;localCursor=overloaded=false;sourceName="直连";baseRx=Volatile.Read(ref received);baseDraw=directFrames=0;fps="采样中";metric.Restart();SetThreadExecutionState(0x80000003);
  }
  vw=next.Width;vh=next.Height;codec=next.Codec;
  panel.Replace(next);
  if(first){ShowLanding(false);Reveal();}
  if(panel.Visible&&next.hw&&next.Present(panel.Handle,panel.Width,panel.Height)){
   gpuFrames++;codec+=" GPU";
   if(!next.shown){next.shown=true;Drawn();}
  }else{
   if(next.hw)codec+=" 硬解";
   panel.Invalidate();if(panel.Visible)panel.Update();
  }
 }
 void Drawn(){
  if(!direct)return;
  directFrames++;
  if(!painted){painted=true;RefreshState();}
 }
 void EndDirect(){
  if(!direct)return;
  direct=localCursor=overloaded=false;panel.Replace(null);Shot.mc_reset();EndStream();
  if(!closed)StartEngine();
 }
 void ReadMedia(Stream pipe){
  Speaker speaker=null;Shot.Decoder decoder=new Shot.Decoder();int misses=0;
  try{
   using(BinaryReader r=new BinaryReader(pipe)){
    while(!closed){
     byte type=r.ReadByte();int n=r.ReadInt32();
     if(type=='E'&&n==0){
      if(speaker!=null){speaker.Dispose();speaker=null;}
      decoder.Dispose();misses=0;Interlocked.Increment(ref networkEpoch);
      UI(()=>EndDirect());continue;
     }
     if(type=='T'&&n==10){
      byte[] mark=r.ReadBytes(n);if(mark.Length!=n)break;
      int epoch=networkEpoch;UI(()=>EchoMedia(mark,epoch));continue;
     }
     if(n<=0||(type=='A'?(n>65536||n%4!=0):((type!='V'&&type!='H'&&type!='X')||n>8388608)))throw new InvalidDataException();
     byte[] bytes=r.ReadBytes(n);if(bytes.Length!=n)break;
     if(type=='A'){
      if(speaker==null)speaker=new Speaker();
      speaker.Add(bytes);continue;
     }
     Interlocked.Increment(ref received);
     Shot shot=decoder.Decode(type,bytes);
     if(shot==null){
      if(++misses==5)UI(()=>{step="解码失败，请在 Mac 停止投屏并勾选 JPEG 兼容模式";RefreshState();});
      continue;
     }
     misses=0;Enqueue(shot,networkEpoch);
    }
   }
  }catch(IOException){}catch(ObjectDisposedException){}
   catch(Exception){UI(()=>{step="直连中断，请重新连接";RefreshState();});}
  finally{
   decoder.Dispose();if(speaker!=null)speaker.Dispose();
   UI(()=>EndDirect());
  }
 }
}
