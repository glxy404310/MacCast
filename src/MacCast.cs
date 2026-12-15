using System;
using System.IO;
using System.Text;
using System.Linq;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Windows.Forms;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Collections.Generic;
using Microsoft.Win32;
using System.Threading;

class Surface:Panel {
 public Surface(){SetStyle(ControlStyles.Selectable,true);TabStop=true;BackColor=Color.Black;}
 Shot current;
 public Action Painted;
 public void Replace(Shot next){
  if(current!=null)current.Dispose();current=next;
  
 }
 protected override void OnPaintBackground(PaintEventArgs e){}
 protected override void OnPaint(PaintEventArgs e){
  if(current==null||Width==0||Height==0)return;
  if(current.Draw(e.Graphics,Width,Height)&&!current.shown){
   current.shown=true;if(Painted!=null)Painted();
  }
 }
}
partial class MacCast:Form,IMessageFilter {
 [DllImport("user32.dll")]static extern bool RegisterHotKey(IntPtr wnd,int id,uint mod,uint key);
 [DllImport("user32.dll")]static extern bool UnregisterHotKey(IntPtr wnd,int id);
 [DllImport("user32.dll")]static extern uint GetClipboardSequenceNumber();
 [DllImport("user32.dll")]static extern bool SetProcessDPIAware();
 [DllImport("user32.dll")]static extern IntPtr GetForegroundWindow();
 [DllImport("imm32.dll")]static extern IntPtr ImmAssociateContext(IntPtr w,IntPtr imc);
 [DllImport("kernel32.dll")]static extern uint SetThreadExecutionState(uint flags);
 static string root=AppDomain.CurrentDomain.BaseDirectory;
 static string home=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"MacCast");
 const string runKey=@"Software\Microsoft\Windows\CurrentVersion\Run";
 const string shortcut="Ctrl + Alt + M";
 static Color bg=Color.FromArgb(16,22,35), ink=Color.FromArgb(238,244,255),dim=Color.FromArgb(161,176,202),accent=Color.FromArgb(111,209,239),mint=Color.FromArgb(114,230,185),line=Color.FromArgb(46,58,80);
 float z;
 Process engine,link;
 StreamWriter writer;
 readonly Queue<string> queue=new Queue<string>();
 readonly AutoResetEvent wake=new AutoResetEvent(false);
 bool closed,online,paired,pairing,access,stream,control,full,hideCursor,hot,preview,pattern,closing;
 bool shift,alt,ctrl;
 int vw=2560,vh=1440;
 string peer="",air="",pin="",fail="",linkFail="",addr="";
 uint sequence;
 Rectangle restore;
 FormWindowState prior;
 Surface panel=new Surface();
 Panel landing=new Panel();
 Label status=new Label();
 Button pair,screen,back,quality,retry,hideBar;
 bool barHidden,barKey;
 ToolStripMenuItem barMenu=new ToolStripMenuItem();
 ToolStripMenuItem disconnectItem=new ToolStripMenuItem("断开直连投屏");
 ToolTip hints=new ToolTip();
 const string barShortcut="Ctrl + Alt + B";
 CheckBox clip,login;
 NotifyIcon tray=new NotifyIcon();
 System.Windows.Forms.Timer timer=new System.Windows.Forms.Timer();
 bool hd, painted;
 string step="";
 DateTime arrived;
 int ticks; DateTime expire;
 int S(float n){return (int)Math.Round(n*z);}
 Font F(float n,bool bold=false){return new Font("Microsoft YaHei UI",S(n),bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Pixel);}
 void Box(Control c,int x,int y,int w,int h){c.SetBounds(S(x),S(y),S(w),S(h));}
 Button Btn(Control parent,string t,bool main,Action fn){
  Button b=new Button(); b.Text=t;b.Font=F(14,true);b.Cursor=Cursors.Hand;b.FlatStyle=FlatStyle.Flat;b.FlatAppearance.BorderSize=0;
  b.ForeColor=main?bg:ink;b.BackColor=main?accent:Color.FromArgb(36,48,69);
  b.FlatAppearance.MouseOverBackColor=main?Color.FromArgb(150,226,250):Color.FromArgb(53,69,94);
  b.Click+=(s,e)=>fn();parent.Controls.Add(b);return b;
 }
 CheckBox Check(string text,int x,int w){
  CheckBox c=new CheckBox();c.Text=text;c.ForeColor=ink;c.Font=F(14);c.Cursor=Cursors.Hand;
  Box(c,x,440,w,32);landing.Controls.Add(c);return c;
 }
 static string Addresses(){
  try{return string.Join("   /   ",NetworkInterface.GetAllNetworkInterfaces().Where(n=>n.OperationalStatus==OperationalStatus.Up&&n.NetworkInterfaceType!=NetworkInterfaceType.Loopback)
   .OrderByDescending(n=>n.GetIPProperties().GatewayAddresses.Count>0)
   .SelectMany(n=>n.GetIPProperties().UnicastAddresses).Where(x=>x.Address.AddressFamily==AddressFamily.InterNetwork)
   .Select(x=>x.Address.ToString()).Where(x=>x.StartsWith("192.168.")||x.StartsWith("10.")||System.Text.RegularExpressions.Regex.IsMatch(x,@"^172\.(1[6-9]|2\d|3[01])\.")||x.StartsWith("169.254.")).Distinct().Take(3));}catch{return "";}
 }
 public MacCast(string[] args){
  preview=args.Contains("--preview");pattern=args.Contains("--pattern");
  if(preview||pattern)home=Path.Combine(root,"test-run");
  Directory.CreateDirectory(home);
  barHidden=File.Exists(Path.Combine(home,"bar-hidden"));
  using(Graphics g=CreateGraphics())z=Math.Min(2.5f,g.DpiX/96f);
  z=Math.Min(z,Math.Min((Screen.PrimaryScreen.WorkingArea.Width-45)/800f,(Screen.PrimaryScreen.WorkingArea.Height-80)/510f));
  Text="MacCast 0.5.2";Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);BackColor=bg;ForeColor=ink;Font=F(14);
  AutoScaleMode=AutoScaleMode.None;ClientSize=new Size(S(800),S(510));MinimumSize=Size;
  StartPosition=FormStartPosition.CenterScreen;DoubleBuffered=true;
  panel.Painted=Drawn;panel.Visible=false;Controls.Add(panel);
  panel.MouseDown+=(s,e)=>{Take();if(!control)return;if(!MoveTo(e.Location)){return;}panel.Capture=true;ButtonEvent(e,true);};
  panel.MouseUp+=(s,e)=>{if(control){MoveTo(e.Location);ButtonEvent(e,false);}panel.Capture=false;};
  panel.MouseMove+=(s,e)=>{if(control)MoveTo(e.Location);};
  panel.MouseWheel+=(s,e)=>{if(control)Send("w "+e.Delta+" 0");};
  panel.MouseLeave+=(s,e)=>ShowCursorAgain();
  panel.MouseEnter+=(s,e)=>{if(control)HidePointer();};
  status.ForeColor=ink;status.Font=F(13);status.TextAlign=ContentAlignment.MiddleLeft;status.Visible=false;Controls.Add(status);
  hideBar=Btn(this,"隐藏底栏",false,()=>ToggleBar());
  hints.SetToolTip(hideBar,"隐藏或显示底栏    "+barShortcut+"\n也可右键托盘中的 MacCast 图标恢复");
  back=Btn(this,"返回设置",false,()=>{Release();if(full)Full(false);ShowLanding(true);});
  screen=Btn(this,"全屏",true,()=>{Full(true);Take();});
  landing.BackColor=bg;Controls.Add(landing);landing.Paint+=PaintHome;
  landing.BringToFront();addr=preview?"192.168.1.20":Addresses();
  hd=!File.Exists(Path.Combine(home,"2K"));
  pair=Btn(landing,"配对 Mac",true,()=>{
   if(paired){
    if(MessageBox.Show(this,"清除键鼠信任并断开控制连接？下次需要在两台电脑上重新配对。","忘记 Mac",MessageBoxButtons.YesNo,MessageBoxIcon.Question)==DialogResult.Yes){Release();Send("forget");}
   }else Send(pairing?"cancel":"pair");
  });
  Box(pair,594,331,158,44);
  retry=Btn(landing,"重新启动",false,()=>{if(stream){ShowLanding(false);Take();return;}StartEngine();});
  Box(retry,608,24,144,36);
  quality=Btn(landing,"",false,()=>{
   if(stream){MessageBox.Show(this,"请先在 Mac 上停止屏幕镜像，再切换清晰度。");return;}
   hd=!hd;
   string f=Path.Combine(home,"2K");if(!hd)File.WriteAllText(f,"");else File.Delete(f);
   StartEngine();
  });Box(quality,553,437,199,37);
  clip=Check("共享文字剪贴板",48,205);clip.Checked=File.Exists(Path.Combine(home,"sync"));
  clip.CheckedChanged+=(s,e)=>{string f=Path.Combine(home,"sync");if(clip.Checked)File.WriteAllText(f,"");else File.Delete(f);if(control)Sync();};
  login=Check("登录 Windows 时启动",267,245);
  using(var k=Registry.CurrentUser.OpenSubKey(runKey)){login.Checked=k!=null&&k.GetValue("MacCast")!=null;}
  login.CheckedChanged+=(s,e)=>{try{using(var k=Registry.CurrentUser.CreateSubKey(runKey)){if(login.Checked)k.SetValue("MacCast","\""+Application.ExecutablePath+"\" --tray");else k.DeleteValue("MacCast",false);}}catch(Exception ex){MessageBox.Show(ex.Message);}};
  Resize+=(s,e)=>Arrange();Arrange();
  Deactivate+=(s,e)=>{barKey=false;Release();if(full)Full(false);};
  tray.Icon=Icon;tray.Text="MacCast";tray.DoubleClick+=(s,e)=>Reveal();
  ContextMenuStrip menu=new ContextMenuStrip();
  menu.Items.Add("打开 MacCast",null,(s,e)=>Reveal());
  menu.Items.Add("切换全屏    "+shortcut,null,(s,e)=>Toggle());
  barMenu.Click+=(s,e)=>ToggleBar();
  menu.Items.Add(barMenu);
  disconnectItem.Click+=(s,e)=>{if(direct){Release();Send("stopvideo");}};
  menu.Items.Add(disconnectItem);
  menu.Items.Add("退出",null,(s,e)=>{closing=true;Close();});tray.ContextMenuStrip=menu;
  Shown+=(s,e)=>{
   if(preview){online=true;hot=true;RefreshState();return;}
   if(!pattern){tray.Visible=true;hot=RegisterHotKey(Handle,409,0x4003,77);Application.AddMessageFilter(this);StartLink();}
   StartEngine();timer.Interval=175;timer.Tick+=Tick;timer.Start();
   if(args.Contains("--tray"))Hide();
  };
  FormClosing+=(s,e)=>{
   if(!closing&&!preview&&!pattern&&e.CloseReason==CloseReason.UserClosing){Release();if(full)Full(false);Hide();e.Cancel=true;tray.ShowBalloonTip(2300,"MacCast",direct?"投屏仍在继续。右键托盘图标可断开直连投屏。":"接收端仍在运行。右键托盘图标可退出。",ToolTipIcon.Info);return;}
   Release();closed=true;timer.Stop();wake.Set();tray.Visible=false;tray.Dispose();hints.Dispose();if(hot)UnregisterHotKey(Handle,409);
   panel.Replace(null);if(direct)Shot.mc_reset();Kill(engine);Kill(link);SetThreadExecutionState(0x80000000);
  };
 }
 void ToggleBar(){
  barHidden=!barHidden;
  if(!preview&&!pattern)try{
   string path=Path.Combine(home,"bar-hidden");
   if(barHidden)File.WriteAllText(path,"1");else File.Delete(path);
  }catch(IOException){}catch(UnauthorizedAccessException){}
  Arrange();
  if(panel.Visible&&GetForegroundWindow()==Handle)panel.Focus();
  panel.Invalidate();RefreshState();
 }
 void Arrange(){
  landing.SetBounds((ClientSize.Width-S(800))/2,(ClientSize.Height-S(510))/2,S(800),S(510));
  int h=(full||barHidden)?0:S(55),w=ClientSize.Width;
  panel.SetBounds(0,0,w,Math.Max(1,ClientSize.Height-h));status.SetBounds(S(18),panel.Bottom,Math.Max(1,w-S(389)),h);
  hideBar.SetBounds(w-S(356),panel.Bottom+S(9),S(104),S(37));
  back.SetBounds(w-S(238),panel.Bottom+S(9),S(104),S(37));screen.SetBounds(w-S(120),panel.Bottom+S(9),S(104),S(37));
  hideBar.Visible=back.Visible=screen.Visible=status.Visible=stream&&!full&&!barHidden&&!landing.Visible;
  barMenu.Text=(barHidden?"显示底栏":"隐藏底栏")+"    "+barShortcut;
 }
 void PaintHome(object o,PaintEventArgs ev){
  Graphics g=ev.Graphics;g.SmoothingMode=SmoothingMode.AntiAlias;g.TextRenderingHint=System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
  Action<string,int,int,int,Color,bool> text=(t,x,y,size,c,b)=>{using(var f=F(size,b))using(var br=new SolidBrush(c))g.DrawString(t,f,br,S(x),S(y));};
  using(var p=new Pen(line,S(1))){g.DrawLine(p,S(48),S(81),S(752),S(81));g.DrawLine(p,S(48),S(416),S(752),S(416));}
  using(var p=new Pen(accent,S(2.4f))){g.DrawRectangle(p,S(50),S(31),S(30),S(20));g.DrawLine(p,S(60),S(57),S(70),S(57));g.DrawLine(p,S(65),S(52),S(65),S(57));}
  text("MacCast",93,24,23,ink,true);
  Color state=direct||online?mint:fail==""?dim:Color.Salmon;
  using(var b=new SolidBrush(state))g.FillEllipse(b,S(240),S(39),S(8),S(8));
  text(direct?"直连投屏中":online?"AirPlay 已就绪":fail==""?"正在启动":"接收端已停止",256,31,15,state,false);
  DrawDevices(g);
  text(pin!=""?"AirPlay 验证码":stream?"正在镜像 Mac":online?"准备接收 Mac 画面":"无线屏幕镜像",45,109,29,ink,true);
  if(pin!="")text(pin,43,155,38,accent,true);
  else{
   text("在 Mac 菜单栏点击「MC」→「开始直连投屏」",47,169,16,dim,false);
   text("默认扩展屏 · 把窗口拖到 MacCast 2K，或选主屏镜像",47,201,16,dim,false);
  }
  text(fail!=""?fail:step!=""?step:hot?"全屏切换     Ctrl + Alt + M":"快捷键被占用，请用窗口按钮切换全屏",47,253,14,fail==""?accent:Color.Salmon,false);
  using(var b=new SolidBrush(Color.FromArgb(26,36,55)))g.FillRectangle(b,S(32),S(304),S(736),S(96));
  string title=linkFail!=""?linkFail:pairing?"等待配对 · 在 Mac 辅助程序中输入下方地址":peer!=""?(access?"控制通道已连接   "+peer:"请在 Mac 上授予辅助功能权限"):paired?"已记住 Mac · 等待辅助程序连接":"用 Windows 键鼠操作 Mac";
  text(title,47,321,16,peer!=""&&access?mint:ink,true);
  text("本机地址    "+(addr==""?"未检测到局域网 IPv4 地址":addr),47,357,14,dim,false);
 }
 void DrawDevices(Graphics g){
  Action<int,int,int,int> display=(x,y,w,h)=>{
   var rc=new Rectangle(S(x),S(y),S(w),S(h));
   using(var brush=new LinearGradientBrush(rc,Color.FromArgb(35,67,128),Color.FromArgb(54,195,204),35))g.FillRectangle(brush,rc);
   var state=g.Save();g.SetClip(rc);using(var br=new SolidBrush(Color.FromArgb(86,131,239,244)))g.FillEllipse(br,S(x+w*.42f),S(y-h*.52f),S(w*.92f),S(h*1.2f));
   using(var br=new SolidBrush(Color.FromArgb(150,20,51,111)))g.FillEllipse(br,S(x-w*.2f),S(y+h*.39f),S(w*1.22f),S(h*1.1f));
   using(var br=new SolidBrush(Color.FromArgb(170,16,31,70)))g.FillEllipse(br,S(x+w*.24f),S(y+h*.58f),S(w*1.2f),S(h));
   g.Restore(state);using(var p=new Pen(Color.FromArgb(155,188,224),S(2)))g.DrawRectangle(p,rc);
  };
  using(var p=new Pen(Color.FromArgb(133,158,192),S(4))){g.DrawLine(p,S(638),S(238),S(638),S(258));g.DrawLine(p,S(606),S(258),S(670),S(258));}
  display(530,116,216,123);
  using(var b=new SolidBrush(bg))g.FillRectangle(b,S(464),S(207),S(135),S(80));
  display(469,212,125,69);
  using(var p=new Pen(Color.FromArgb(190,216,240),S(4)))g.DrawLine(p,S(458),S(284),S(605),S(284));
 }
 void RefreshState(){
  disconnectItem.Enabled=direct;
  pair.Text=paired?"忘记配对":pairing?"取消配对":"配对 Mac";pair.Enabled=linkFail=="";
  retry.Text=stream?"返回画面":"重启接收端";quality.Text=hd?"AirPlay 1080p  →  2K":"AirPlay 2K  →  1080p";
  string controlText=!ackSupported?"旧版 Mac · 已发送控制请求，请更新到 0.5":ack==0?"等待 Mac 确认控制":ack==1?"Mac 已允许控制":ack==2?"Mac 已收到输入":ack==3?"Mac 光标已响应":"光标未就位，请重新点击画面";
  status.Text=controlProblem!=""?controlProblem:!painted&&step!=""?step:control?controlText:peer==""?"仅镜像    ·    返回设置可配对键鼠":!access?"请在 Mac 辅助功能中移除旧版，再添加新版 MacCast":peer!=air?"投屏来源与配对地址不一致，已暂停控制":"点击画面开始控制 Mac";
  Text="MacCast 0.5.2  ·  "+(stream&&barHidden&&!full&&!landing.Visible?"Ctrl+Alt+B 显示底栏  ·  ":"")+(direct?sourceName+"  ·  "+vw+" × "+vh+"  ·  "+codec+"  ·  "+fps:painted?vw+" × "+vh+"   已绘制":step!=""?step:online?"等待镜像":"接收端");landing.Invalidate();
 }
 void ShowLanding(bool yes){landing.Visible=yes;panel.Visible=!yes;if(yes)landing.BringToFront();else panel.BringToFront();Arrange();RefreshState();}
 void Reveal(){Show();if(WindowState==FormWindowState.Minimized)WindowState=FormWindowState.Normal;Activate();}
 void Full(bool on){
  if(full==on)return;
  if(on){prior=WindowState;restore=prior==FormWindowState.Normal?Bounds:RestoreBounds;Rectangle b=Screen.FromControl(this).Bounds;WindowState=FormWindowState.Normal;full=true;FormBorderStyle=FormBorderStyle.None;if(pattern)b.Location=new Point(-30000,-30000);Bounds=b;}
  else{full=false;FormBorderStyle=FormBorderStyle.Sizable;Bounds=restore;if(prior==FormWindowState.Maximized)WindowState=prior;}
  Arrange();
 }
 void Toggle(){
  if(full){Release();Full(false);WindowState=FormWindowState.Minimized;return;}
  Reveal();if(stream){ShowLanding(false);Full(true);Take();}
 }
 protected override void WndProc(ref Message m){if(m.Msg==0x312&&m.WParam.ToInt32()==409){Toggle();return;}base.WndProc(ref m);}
 void StartLink(){
  try{
   link=Run("Link.exe","",true,LinkLine);
   writer=new StreamWriter(link.StandardInput.BaseStream,new UTF8Encoding(false));
   var t=new Thread(new ThreadStart(()=>{try{while(!closed){wake.WaitOne();while(!closed){string s;lock(queue){if(queue.Count==0)break;s=queue.Dequeue();}writer.WriteLine(s);writer.Flush();}}}catch{UI(()=>{controlProblem="键鼠发送失败，请重启 Windows 接收端";Release();RefreshState();});}}));t.IsBackground=true;t.Start();
  }catch{linkFail="控制服务启动失败，请重新解压";RefreshState();}
 }
 void Send(string s){if(link==null||closed)return;lock(queue){queue.Enqueue(s);}wake.Set();}
 void StartEngine(){
  Release();Kill(engine);engine=null;stream=online=false;painted=false;air=pin=fail=step="";ShowLanding(true);
  try{
   File.WriteAllText(Path.Combine(home,"empty.rc"),"");
   string arg="-rc empty.rc -n MacCast -nh -pin -key air.key -reg air.reg -nofreeze -s "+(hd?"1920x1080":"2560x1440")+"@60 -fps 30 -avdec -vsync no -vs appsink -as wasapi2sink";
   engine=Run(@"engine\uxplay.exe",arg,false,EngineLine);
  }catch(Exception ex){fail="启动失败，请完整解压后重试";Debug.WriteLine(ex);}
  RefreshState();
 }
 static void Kill(Process p){try{if(p!=null&&!p.HasExited)p.Kill();}catch{}}
 Process Run(string path,string args,bool channel,Action<string> next){
  var p=new Process();var s=p.StartInfo;
  s.FileName=Path.Combine(root,path);s.WorkingDirectory=home;s.Arguments=args;
  s.CreateNoWindow=true;s.UseShellExecute=false;s.RedirectStandardInput=channel;s.RedirectStandardOutput=true;s.RedirectStandardError=true;s.StandardOutputEncoding=Encoding.UTF8;
  if(!channel){
   s.EnvironmentVariables["GST_PLUGIN_SYSTEM_PATH_1_0"]=Path.Combine(root,@"engine\plugins");s.EnvironmentVariables["GST_PLUGIN_PATH_1_0"]="";
   s.EnvironmentVariables["GST_REGISTRY_1_0"]=Path.Combine(home,"gst.bin");s.EnvironmentVariables["GST_REGISTRY_FORK"]="no";
   s.EnvironmentVariables["MC_PARENT"]=panel.Handle.ToInt64().ToString();
   s.EnvironmentVariables.Remove("MC_PATTERN");if(pattern)s.EnvironmentVariables["MC_PATTERN"]="1";
  }
  p.OutputDataReceived+=(o,e)=>{if(e.Data==null||closed)return;if(!channel&&!e.Data.StartsWith("MC:"))return;
   UI(()=>{if(p==(channel?link:engine))next(e.Data);});};
  p.ErrorDataReceived+=(o,e)=>{if(pattern&&e.Data!=null)File.AppendAllText(Path.Combine(home,"pattern.txt"),e.Data+"\n");};
  p.EnableRaisingEvents=true;
  p.Exited+=(o,e)=>UI(()=>{if(p==(channel?link:engine)){
   if(channel){Release();EndDirect();peer="";linkFail="键鼠服务停止，请检查端口 47632";}
   else{EndStream();online=false;fail="接收端已停止，请重启接收端  ("+p.ExitCode+")";}
   RefreshState();
  }});
  p.Start();p.BeginOutputReadLine();
  if(channel){
   Stream streamPipe=p.StandardError.BaseStream;
   Thread reader=new Thread(()=>ReadMedia(streamPipe));reader.IsBackground=true;reader.Start();
  }else p.BeginErrorReadLine();return p;
 }
 void UI(Action a){try{if(!closed)BeginInvoke(a);}catch(InvalidOperationException){}}
 void EndStream(){controlProblem="";Release();if(full)Full(false);air=step="";if(stream)pin="";painted=stream=false;ShowLanding(true);SetThreadExecutionState(0x80000000);}
 void EngineLine(string s){
  var a=s.Trim().Split(' ');
  switch(a[0]){
  case "MC:READY":online=true;break;
  case "MC:PIN":if(a.Length>1){pin=a[1];expire=DateTime.UtcNow.AddMinutes(2);Reveal();ShowLanding(true);}break;
  case "MC:PEER":if(a.Length>1){Release();pin="";step="已连接，等待 Mac 选择显示内容";air=a[1].Replace("::ffff:","");}break;
  case "MC:END":EndStream();break;
  case "MC:VIDEO":
   if(!painted){step="已收到尺寸，等待 Mac 发送画面";pin="";}
   break;
  case "MC:DATA":
   if(!painted)step="已收到视频数据，正在解码";
   break;
  case "MC:PAUSE":
   Release();painted=false;step="Mac 暂停发送画面，请在显示器设置中选择镜像";break;
  case "MC:RESUME":
   if(!painted)step="Mac 已恢复发送，等待画面";break;
  case "MC:ERROR":
   Release();painted=false;step="解码失败，请停止镜像后重新连接";break;
  case "MC:DECODE":
   if(!painted){step="已解码，等待绘制";arrived=DateTime.UtcNow;}
   if(!stream){stream=true;pin="";SetThreadExecutionState(0x80000003);ShowLanding(false);Reveal();}
   break;
  case "MC:FRAME":
   int w,h;
   if(a.Length>=3&&int.TryParse(a[1],out w)&&int.TryParse(a[2],out h)&&w>0&&h>0){vw=w;vh=h;}
   if(stream){painted=true;step="";}
   break;
  }
  RefreshState();
 }
 bool ackSupported;
 int ack;
 string controlProblem="";
 Stopwatch waiting=new Stopwatch();
 void LinkLine(string v){
  var a=v.Split(' ');
  switch(a[0]){
   case "LISTEN":paired=a.Length>1&&a[1]=="true";pairing=false;break;
   case "PAIR":pairing=true;addr=Addresses();break;
   case "CANCEL":pairing=false;break;
   case "CHECK":
    if(a.Length==3&&pairing){
     string msg="Mac 上也显示 "+a[1]+" 吗？\n\n仅在两边一致时确认，允许与 "+a[2]+" 建立键鼠连接。";
     bool yes=MessageBox.Show(this,msg,"MacCast 配对确认",MessageBoxButtons.YesNo,MessageBoxIcon.Question,MessageBoxDefaultButton.Button2)==DialogResult.Yes;
     Send(yes?"yes "+a[1]:"cancel");
    }break;
   case "ON":controlProblem="";ackSupported=false;paired=true;pairing=false;peer=a[1];access=false;break;
   case "OFF":controlProblem="";Release();EndDirect();access=false;peer="";break;
   case "input_v4":ackSupported=true;break;
   case "focus_ok":if(control&&ack==0)ack=1;break;
   case "input_ok":if(control&&ack<=1){ack=2;HidePointer();}break;
   case "cursor_ok":if(control){ack=3;HidePointer();}break;
   case "cursor_failed":if(control){ack=4;ShowCursorAgain();if(barHidden&&!full)ToggleBar();}break;
   case "access":access=true;break;
   case "denied":controlProblem="";Release();access=false;break;
   case "clip":if(control&&clip.Checked&&a.Length==2){try{
    byte[] bytes=Convert.FromBase64String(a[1]);if(bytes.Length>0&&bytes.Length<=262144){Clipboard.SetText(Encoding.UTF8.GetString(bytes));sequence=GetClipboardSequenceNumber();}
   }catch{}}return;
   case "ERROR":linkFail="键鼠服务不可用，请检查端口或配对目录";break;
  }RefreshState();
 }
 void Tick(object sender,EventArgs e){
  SampleRates();
  if(control&&ackSupported&&ack==0&&waiting.ElapsedMilliseconds>2500){
   controlProblem="Mac 未确认控制，已暂停键鼠。请点击画面重试";Release();
  }
  ticks++;if(stream&&!painted&&step=="已解码，等待绘制"&&(DateTime.UtcNow-arrived).TotalSeconds>5){step="已解码，显示窗口尚未绘制";RefreshState();}if(pin!=""&&DateTime.UtcNow>expire){pin="";RefreshState();}if(pattern&&stream){if(ticks==10)Full(true);if(ticks==15)Full(false);}if(control){
   if(GetForegroundWindow()!=Handle||!panel.Focused||WindowState==FormWindowState.Minimized){Release();return;}
   if(clip.Checked&&sequence!=GetClipboardSequenceNumber())ClipboardOut();
  }
  
 }
 void Sync(){Send("sync "+(clip.Checked?"1":"0"));sequence=GetClipboardSequenceNumber();if(clip.Checked)ClipboardOut();}
 void ClipboardOut(){
  try{
   uint seq=GetClipboardSequenceNumber();
   if(Clipboard.ContainsFileDropList()||Clipboard.ContainsImage()||!Clipboard.ContainsText()){sequence=seq;return;}
   var t=Clipboard.GetText();byte[] data=Encoding.UTF8.GetBytes(t);
   if(data.Length>0&&data.Length<=262144)Send("clip "+Convert.ToBase64String(data));
   sequence=seq;
  }catch(ExternalException){}
 }
 void HidePointer(){if(direct&&localCursor){ShowCursorAgain();return;}if((!ackSupported||ack>0&&ack!=4)&&!hideCursor&&panel.ClientRectangle.Contains(panel.PointToClient(Cursor.Position))){Cursor.Hide();hideCursor=true;}}
 void ShowCursorAgain(){if(hideCursor){Cursor.Show();hideCursor=false;}}
 void Release(){
  ShowCursorAgain();if(!control)return;control=false;panel.Capture=false;ctrl=alt=shift=false;Send("blur");RefreshState();
 }
 void Take(){
  if(!stream||landing.Visible||!painted)return;
  panel.Focus();if(!access||peer==""||air!=peer||!panel.Focused||control)return;
  ImmAssociateContext(panel.Handle,IntPtr.Zero);
  controlProblem="";ack=0;waiting.Restart();control=true;Send("focus");Sync();HidePointer();RefreshState();
 }
 bool MoveTo(Point pt){
  double scale=Math.Min(panel.Width/(double)vw,panel.Height/(double)vh);
  double x=(pt.X-(panel.Width-vw*scale)/2)/(vw*scale),y=(pt.Y-(panel.Height-vh*scale)/2)/(vh*scale);
  if(!panel.Capture&&(x<0||x>1||y<0||y>1)){ShowCursorAgain();return false;}
  HidePointer();Send("m "+Norm(x)+" "+Norm(y));return true;
 }
 static int Norm(double v){return (int)Math.Round(65535*Math.Max(0,Math.Min(1,v)));}
 void ButtonEvent(MouseEventArgs e,bool on){int b=e.Button==MouseButtons.Left?0:e.Button==MouseButtons.Right?1:e.Button==MouseButtons.Middle?2:-1;if(b>=0)Send("b "+b+(on?" 1":" 0"));}
 bool BarChord(int key,bool down,Keys mods,bool repeat){
  if(key==66&&(barKey||(!full&&(mods&(Keys.Control|Keys.Alt))==(Keys.Control|Keys.Alt)))){
   if(down&&!barKey&&!repeat){barKey=true;ToggleBar();}
   if(!down)barKey=false;
   return true;
  }
  return false;
 }
 public bool PreFilterMessage(ref Message msg){
  if(!stream||landing.Visible||GetForegroundWindow()!=Handle)return false;
  if(msg.Msg!=0x100&&msg.Msg!=0x101&&msg.Msg!=0x104&&msg.Msg!=0x105)return false;
  int key=msg.WParam.ToInt32();bool down=(msg.Msg&1)==0;
  if(BarChord(key,down,Control.ModifierKeys,(msg.LParam.ToInt64()&0x40000000)!=0))return true;
  if(key==122&&down&&(msg.LParam.ToInt64()&0x40000000)==0){if(full){Release();Full(false);}else{Full(true);Take();}return true;}
  if(!control||!panel.Focused)return false;
  bool right=(msg.LParam.ToInt64()&0x1000000)!=0;
  if(key==16){shift=down;key=((msg.LParam.ToInt64()>>16)&255)==54?161:160;}
  if(key==17){ctrl=down;key=right?163:162;}
  if(key==18){alt=down;key=right?165:164;}
  if(key==9&&alt||key==115&&alt||key==91||key==92){Release();return false;}
  if(key==77&&ctrl&&alt){if(!hot&&down)Toggle();return true;}
  if(key==27&&ctrl&&shift&&down){Release();if(full)Full(false);return true;}
  if(key==86&&ctrl&&clip.Checked&&down&&sequence!=GetClipboardSequenceNumber())ClipboardOut();
  Send("k "+key+(down?" 1":" 0"));return true;
 }
 [STAThread]static void Main(string[] args){
  SetProcessDPIAware();Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
  bool test=args.Contains("--preview")||args.Contains("--pattern");bool first;
  using(var m=new Mutex(true,"Local\\MacCast.Receiver"+(test?".Test":""),out first)){
   if(!first){MessageBox.Show("MacCast 已在运行。双击右下角托盘中的 MacCast 图标即可打开。");return;}
   var f=new MacCast(args);
   if(test){
    f.StartPosition=FormStartPosition.Manual;f.Location=new Point(-30000,-30000);
    var t=new System.Windows.Forms.Timer();t.Interval=args.Contains("--pattern")?3600:500;
    t.Tick+=(s,e)=>{t.Stop();using(var b=new Bitmap(f.landing.Width,f.landing.Height)){f.landing.DrawToBitmap(b,new Rectangle(Point.Empty,b.Size));b.Save(Path.Combine(home,"window.png"));} File.WriteAllText(Path.Combine(home,"result.txt"),"painted="+f.painted+" stream="+f.stream+" status="+f.status.Text+" fail="+f.fail);f.Close();};
    t.Start();
   }
   Application.Run(f);
  }
 }
}
