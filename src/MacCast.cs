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
using System.Collections.Concurrent;
using Microsoft.Win32;
using System.Threading;

sealed class LandingPanel:Panel {
 public LandingPanel(){DoubleBuffered=true;ResizeRedraw=true;}
}
class Surface:Panel {
 public Surface(){SetStyle(ControlStyles.Selectable,true);TabStop=true;BackColor=Color.Black;}
 Shot current;
 public Action<Shot> Painted;
 public Action DrawFailed;
 public void Replace(Shot next){
  if(current!=null)current.Dispose();current=next;
  
 }
 protected override void OnPaintBackground(PaintEventArgs e){}
 protected override void OnPaint(PaintEventArgs e){
  if(Width==0||Height==0)return;
  if(current==null){e.Graphics.Clear(Color.Black);return;}
  if(current.Draw(e.Graphics,Width,Height))Painted(current);
  else DrawFailed();
 }
}
partial class MacCast:Form,IMessageFilter {
 [DllImport("user32.dll")]static extern bool RegisterHotKey(IntPtr wnd,int id,uint mod,uint key);
 [DllImport("user32.dll")]static extern bool UnregisterHotKey(IntPtr wnd,int id);
 [DllImport("user32.dll")]static extern uint GetClipboardSequenceNumber();
 [DllImport("user32.dll")]static extern bool SetProcessDPIAware();
 [DllImport("user32.dll")]static extern bool SetProcessDpiAwarenessContext(IntPtr context);
 [StructLayout(LayoutKind.Sequential)]struct RECT {public int left,top,right,bottom;}
 [DllImport("user32.dll")]static extern IntPtr GetForegroundWindow();
 [DllImport("imm32.dll")]static extern IntPtr ImmAssociateContext(IntPtr w,IntPtr imc);
 [DllImport("kernel32.dll")]static extern uint SetThreadExecutionState(uint flags);
 static string root=AppDomain.CurrentDomain.BaseDirectory;
 static string home=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"MacCast");
 const string runKey=@"Software\Microsoft\Windows\CurrentVersion\Run";
 const string shortcut="Ctrl + Alt + M";
 const int HomeWidth=680, HomeHeight=528, MarginX=28, CardWidth=HomeWidth-2*MarginX;
 const int ConnectionY=160, PreferencesY=288, RowHeight=64;
 static readonly Color bg=Color.FromArgb(245,245,245),card=Color.White,cardBorder=Color.FromArgb(226,226,226),
  divider=Color.FromArgb(237,237,237),ink=Color.FromArgb(26,26,26),dim=Color.FromArgb(92,92,92),
  accent=Color.FromArgb(0,103,192),green=Color.FromArgb(15,108,48),ochre=Color.FromArgb(132,79,0),
  red=Color.FromArgb(171,24,27),barBg=Color.FromArgb(32,32,32),barLine=Color.FromArgb(52,52,52),
  barInk=Color.FromArgb(242,242,242),barDim=Color.FromArgb(190,190,190),
  mint=Color.FromArgb(112,201,148),amber=Color.FromArgb(245,201,116),coral=Color.FromArgb(255,152,152);
 const ControlStyles paintStyles=ControlStyles.UserPaint|ControlStyles.AllPaintingInWmPaint|ControlStyles.OptimizedDoubleBuffer|ControlStyles.ResizeRedraw;
 static void Prepare(Graphics g){
  g.SmoothingMode=SmoothingMode.AntiAlias;
  g.TextRenderingHint=System.Drawing.Text.TextRenderingHint.ClearTypeGridFit;
 }
 static GraphicsPath Rounded(RectangleF r,float radius){
  float d=Math.Min(radius*2,Math.Min(r.Width,r.Height));
  var path=new GraphicsPath();
  path.AddArc(r.Left,r.Top,d,d,180,90);path.AddArc(r.Right-d,r.Top,d,d,270,90);
  path.AddArc(r.Right-d,r.Bottom-d,d,d,0,90);path.AddArc(r.Left,r.Bottom-d,d,d,90,90);
  path.CloseFigure();return path;
 }
 static void RoundBox(Graphics g,RectangleF r,float radius,Color fill,Color border,float width=1){
  r.Inflate(-width/2,-width/2);
  using(var path=Rounded(r,radius)){
   if(!fill.IsEmpty)using(var b=new SolidBrush(fill))g.FillPath(b,path);
   if(!border.IsEmpty)using(var p=new Pen(border,width))g.DrawPath(p,path);
  }
 }
 static void Dot(Graphics g,Color color,float x,float y,float diameter){
  using(var b=new SolidBrush(color))g.FillEllipse(b,x,y,diameter,diameter);
 }
 const TextFormatFlags textFlags=TextFormatFlags.SingleLine|TextFormatFlags.VerticalCenter|
  TextFormatFlags.NoPrefix|TextFormatFlags.NoPadding|TextFormatFlags.EndEllipsis;
 static void Caption(Graphics g,string text,Font font,Color color,Rectangle area,TextFormatFlags align=TextFormatFlags.Left){
  if(area.Width>0)TextRenderer.DrawText(g,text,font,area,color,textFlags|align);
 }
 static int TextWidth(Graphics g,string value,Font font){
  return TextRenderer.MeasureText(g,value,font,new Size(int.MaxValue,int.MaxValue),textFlags & ~TextFormatFlags.EndEllipsis).Width;
 }
 enum Variant {Primary,Secondary,Toolbar}
 sealed class RoundedButton:Button {
  public float Zoom=1;
  Variant variant;
  bool hover,pressed,space;
  public Variant Kind{
   get{return variant;}
   set{if(variant!=value){variant=value;Invalidate();}}
  }
  public RoundedButton(){
   FlatStyle=FlatStyle.Flat;FlatAppearance.BorderSize=0;Cursor=Cursors.Hand;
   SetStyle(paintStyles,true);
  }
  protected override void OnEnabledChanged(EventArgs e){
   base.OnEnabledChanged(e);Cursor=Enabled?Cursors.Hand:Cursors.Default;
   hover=pressed=space=false;Invalidate();
  }
  protected override void OnMouseEnter(EventArgs e){base.OnMouseEnter(e);hover=true;Invalidate();}
  protected override void OnMouseLeave(EventArgs e){base.OnMouseLeave(e);hover=false;Invalidate();}
  protected override void OnMouseDown(MouseEventArgs e){base.OnMouseDown(e);pressed=e.Button==MouseButtons.Left;Invalidate();}
  protected override void OnMouseCaptureChanged(EventArgs e){base.OnMouseCaptureChanged(e);if(!Capture){pressed=false;Invalidate();}}
  protected override void OnMouseUp(MouseEventArgs e){base.OnMouseUp(e);pressed=false;Invalidate();}
  protected override void OnKeyDown(KeyEventArgs e){base.OnKeyDown(e);if(e.KeyCode==Keys.Space){space=true;Invalidate();}}
  protected override void OnKeyUp(KeyEventArgs e){base.OnKeyUp(e);if(e.KeyCode==Keys.Space){space=false;Invalidate();}}
  protected override void OnLostFocus(EventArgs e){base.OnLostFocus(e);space=false;Invalidate();}
  protected override void OnPaintBackground(PaintEventArgs e){}
  protected override void OnPaint(PaintEventArgs e){
   Graphics g=e.Graphics;g.Clear(BackColor);Prepare(g);
   bool down=space||(pressed&&hover);
   Color fill,border,fg;
   if(!Enabled){fill=bg;border=cardBorder;fg=Color.Gray;}
   else switch(variant){
    case Variant.Primary:
     fill=down?Color.FromArgb(0,75,144):hover?Color.FromArgb(0,91,170):accent;
     border=Color.Empty;fg=Color.White;break;
    case Variant.Toolbar:
     fill=down?Color.FromArgb(48,48,48):hover?Color.FromArgb(65,65,65):Color.FromArgb(45,45,45);
     border=Color.FromArgb(72,72,72);fg=barInk;break;
    default:
     fill=down?Color.FromArgb(235,235,235):hover?bg:card;
     border=Color.FromArgb(211,211,211);fg=down?dim:ink;break;
   }
   RoundBox(g,ClientRectangle,6*Zoom,fill,border);
   if(Focused&&ShowFocusCues){
    RectangleF ring=ClientRectangle;ring.Inflate(-3*Zoom,-3*Zoom);
    RoundBox(g,ring,3*Zoom,Color.Empty,variant==Variant.Secondary?ink:Color.White,2*Zoom);
   }
   Caption(g,Text,Font,fg,ClientRectangle,TextFormatFlags.HorizontalCenter);
  }
 }
 sealed class ToggleSwitch:CheckBox {
  public float Zoom=1;
  bool hover,pressed;
  public ToggleSwitch(){
   SetStyle(paintStyles,true);Cursor=Cursors.Hand;BackColor=card;AutoSize=false;
  }
  protected override void OnMouseEnter(EventArgs e){base.OnMouseEnter(e);hover=true;Invalidate();}
  protected override void OnMouseLeave(EventArgs e){base.OnMouseLeave(e);hover=false;Invalidate();}
  protected override void OnMouseDown(MouseEventArgs e){base.OnMouseDown(e);pressed=e.Button==MouseButtons.Left;Invalidate();}
  protected override void OnMouseCaptureChanged(EventArgs e){base.OnMouseCaptureChanged(e);if(!Capture){pressed=false;Invalidate();}}
  protected override void OnKeyDown(KeyEventArgs e){base.OnKeyDown(e);if(e.KeyCode==Keys.Space){pressed=true;Invalidate();}}
  protected override void OnKeyUp(KeyEventArgs e){base.OnKeyUp(e);if(e.KeyCode==Keys.Space){pressed=false;Invalidate();}}
  protected override void OnLostFocus(EventArgs e){base.OnLostFocus(e);pressed=false;Invalidate();}
  protected override void OnCheckedChanged(EventArgs e){base.OnCheckedChanged(e);Invalidate();}
  protected override void OnPaintBackground(PaintEventArgs e){}
  protected override void OnPaint(PaintEventArgs e){
   Graphics g=e.Graphics;g.Clear(BackColor);Prepare(g);
   float z=Zoom,x=Width-44*z,y=(Height-20*z)/2;
   Color edge=Enabled?dim:Color.LightGray;
   Color on=!Enabled?edge:pressed?Color.FromArgb(0,75,144):hover?Color.FromArgb(0,91,170):accent;
   var track=new RectangleF(x,y,40*z,20*z);
   RoundBox(g,track,10*z,Checked?on:pressed?divider:hover?bg:card,Checked?on:edge,z);
   float d=(Enabled&&(pressed||hover)?14:12)*z;
   Dot(g,Checked?card:edge,x+(Checked?30:10)*z-d/2,y+10*z-d/2,d);
   if(Focused&&ShowFocusCues){
    track.Inflate(3*z,3*z);
    RoundBox(g,track,13*z,Color.Empty,ink,2*z);
   }
  }
 }
 sealed class ToastLabel:Label {
  public float Zoom=1;
  public Color Signal=amber;
  public ToastLabel(){SetStyle(paintStyles,true);}
  protected override void OnSizeChanged(EventArgs e){
   base.OnSizeChanged(e);
   var previous=Region;
   if(previous!=null)previous.Dispose();
   if(Width<=0||Height<=0){Region=null;return;}
   using(var path=Rounded(ClientRectangle,Height/2f))Region=new Region(path);
  }
  protected override void OnPaintBackground(PaintEventArgs e){}
  protected override void OnPaint(PaintEventArgs e){
   Graphics g=e.Graphics;g.Clear(BackColor);Prepare(g);
   RoundBox(g,ClientRectangle,Height/2f,barBg,Color.FromArgb(90,90,90));
   int padding=(int)Math.Ceiling(16*Zoom);
   int left=Math.Max(padding,(Width-TextWidth(g,Text,Font)-padding)/2);
   Dot(g,Signal,left,Height/2f-4*Zoom,8*Zoom);
   Caption(g,Text,Font,barInk,new Rectangle(left+padding,0,Width-left-2*padding,Height));
  }
 }
 float z;
 Font bodyFont,captionFont,telemetryFont;
 Process engine,link;
 BlockingCollection<string> outgoing;
 Thread writerThread,mediaThread;
 volatile bool closed;
 bool online,paired,pairing,access,stream,control,full,hideCursor,hot,preview,pattern,closing;
 bool lShift,rShift,lCtrl,rCtrl,lAlt,rAlt;
 int vw=2560,vh=1440;
 string peer="",air="",pin="",fail="",linkFail="",addr="";
 uint sequence;
 Rectangle restore;
 FormWindowState prior;
 Surface panel=new Surface();
 Panel landing=new LandingPanel();
 Label status=new Label(),telemetry=new Label();
 ToastLabel warning=new ToastLabel();
 DateTime warningUntil,copiedUntil;
 Button pair,screen,back,quality,retry,hideBar;
 RoundedButton copyAddr,disconnectBtn;
 Color barSignal;
 bool barHidden,barForced,barKey;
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
 Font F(float n,bool bold=false){return new Font("Microsoft YaHei UI",n*z,bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Pixel);}
 Font Mono(float n,bool bold=false){
  var style=bold?FontStyle.Bold:FontStyle.Regular;
  var font=new Font("Consolas",n*z,style,GraphicsUnit.Pixel);
  if(font.Name=="Consolas")return font;
  font.Dispose();return new Font(FontFamily.GenericMonospace,n*z,style,GraphicsUnit.Pixel);
 }
 void Box(Control c,int x,int y,int w,int h){c.SetBounds(S(x),S(y),S(w),S(h));}
 void SetScale(float dpi,Rectangle area){
  z=Math.Max(0.75f,Math.Min(Math.Min(2.5f,dpi/96f),Math.Min((area.Width-45f)/HomeWidth,(area.Height-80f)/HomeHeight)));
 }
 void ScaleControls(){
  if(bodyFont==null||bodyFont.Size!=14*z){
   Font[] previous={bodyFont,captionFont,telemetryFont};
   Font=bodyFont=F(14);captionFont=F(12);
   foreach(RoundedButton b in new[]{pair,screen,back,quality,retry,hideBar,copyAddr,disconnectBtn})
    b.Zoom=z;
   ((ToggleSwitch)clip).Zoom=((ToggleSwitch)login).Zoom=warning.Zoom=z;
   telemetry.Font=telemetryFont=Mono(12);
   foreach(var old in previous)if(old!=null)old.Dispose();
  }
  int right=HomeWidth-MarginX-20;
  Box(pair,right-112,ConnectionY+12,112,32);
  Box(copyAddr,right-76,ConnectionY+68,76,32);
  Box(clip,right-48,PreferencesY+12,52,40);
  Box(login,right-48,PreferencesY+RowHeight+12,52,40);
  Box(quality,right-148,PreferencesY+2*RowHeight+16,148,32);
  Box(disconnectBtn,HomeWidth-MarginX-216,20,96,32);
  Box(retry,HomeWidth-MarginX-112,20,112,32);
  MinimumSize=SizeFromClientSize(new Size(S(HomeWidth),S(HomeHeight)));
 }
 RoundedButton Btn(Control parent,string t,Variant kind,Action fn){
  var b=new RoundedButton{Text=t,Kind=kind,BackColor=parent==landing?bg:barBg};
  b.Click+=(s,e)=>fn();parent.Controls.Add(b);return b;
 }
 CheckBox Check(string text){
  var c=new ToggleSwitch{Text=text,AccessibleName=text};
  landing.Controls.Add(c);return c;
 }
 void Disconnect(){if(direct){Release();Send("stopvideo");}}
 string PrimaryAddress(){return addr.Split('/')[0].Trim();}
 void UpdateAddress(){
  copiedUntil=DateTime.MinValue;copyAddr.Text="复制";copyAddr.Enabled=addr!="";
  copyAddr.AccessibleName=addr==""?"无可用的本机局域网地址":"复制本机局域网地址 "+PrimaryAddress();
  hints.SetToolTip(copyAddr,addr==""?"未检测到局域网 IPv4 地址":"复制 "+PrimaryAddress()+(addr.Contains("/")?"\n可用地址  "+addr:""));
 }
 void CopyAddress(){
  if(addr=="")return;
  try{
   Clipboard.SetText(PrimaryAddress());
   copyAddr.Text="已复制";copiedUntil=DateTime.UtcNow.AddSeconds(1.8);
  }catch(ExternalException){hints.Show("剪贴板忙，请重试",copyAddr,1800);}
 }
 static string Addresses(){
  try{
   string[] virtualNames={"vEthernet","Hyper-V","WSL","VMware","VirtualBox","TAP","TUN","ZeroTier","Tailscale","Clash","Wintun"};
   var addresses=(from n in NetworkInterface.GetAllNetworkInterfaces()
    where n.OperationalStatus==OperationalStatus.Up&&n.NetworkInterfaceType!=NetworkInterfaceType.Loopback
    let props=n.GetIPProperties()
    let name=n.Name+" "+n.Description
    let virt=virtualNames.Any(s=>name.IndexOf(s,StringComparison.OrdinalIgnoreCase)>=0)
    let lan=n.NetworkInterfaceType==NetworkInterfaceType.Ethernet||n.NetworkInterfaceType==NetworkInterfaceType.Wireless80211
    let gateway=props.GatewayAddresses.Any(g=>g.Address.AddressFamily==AddressFamily.InterNetwork)
    from entry in props.UnicastAddresses
    where entry.Address.AddressFamily==AddressFamily.InterNetwork
    let ip=entry.Address.ToString()
    let local=ip.StartsWith("169.254.")
    where local||ip.StartsWith("192.168.")||ip.StartsWith("10.")||System.Text.RegularExpressions.Regex.IsMatch(ip,@"^172\.(1[6-9]|2\d|3[01])\.")
    orderby local,virt,lan&&gateway descending,lan descending,gateway descending
    select new{ip,fallback=virt||local}).ToArray();
   bool fallback=addresses.All(a=>a.fallback);
   return string.Join("   /   ",addresses.Where(a=>fallback||!a.fallback).Select(a=>a.ip).Distinct().Take(3));
  }catch{return "";}
 }
 void RefreshAddresses(){
  if(preview)return;
  string next=Addresses();
  if(addr!=next){
   addr=next;UpdateAddress();
   landing.Invalidate();
  }
 }
 void AddressChanged(object sender,EventArgs e){UI(RefreshAddresses);}
 public MacCast(string[] args){
  preview=args.Contains("--preview");pattern=args.Contains("--pattern");
  if(preview||pattern)home=Path.Combine(root,"test-run");
  Directory.CreateDirectory(home);
  barHidden=File.Exists(Path.Combine(home,"bar-hidden"));
  using(Graphics g=CreateGraphics())SetScale(g.DpiX,Screen.PrimaryScreen.WorkingArea);
  Text="MacCast 0.5.5";Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);BackColor=bg;ForeColor=ink;
  AutoScaleMode=AutoScaleMode.None;ClientSize=new Size(S(HomeWidth),S(HomeHeight));
  StartPosition=FormStartPosition.CenterScreen;DoubleBuffered=true;
  panel.Painted=Drawn;panel.DrawFailed=DrawFailed;panel.Visible=false;Controls.Add(panel);
  warning.Visible=false;warning.TabStop=false;warning.TextAlign=ContentAlignment.MiddleCenter;
  warning.ForeColor=barInk;warning.BackColor=Color.Black;panel.Controls.Add(warning);
  panel.MouseDown+=(s,e)=>{if(!VideoBounds().Contains(e.Location))return;Take();if(!control)return;if(!MoveTo(e.Location)){return;}panel.Capture=true;ButtonEvent(e,true);};
  panel.MouseUp+=(s,e)=>{if(control){MoveTo(e.Location);ButtonEvent(e,false);}panel.Capture=false;};
  panel.MouseMove+=(s,e)=>{if(control)MoveTo(e.Location);};
  panel.MouseWheel+=(s,e)=>{if(control)Send("w "+e.Delta+" 0");};
  panel.MouseLeave+=(s,e)=>ShowCursorAgain();
  panel.MouseEnter+=(s,e)=>{if(control)UpdatePointer();};
  panel.SizeChanged+=(s,e)=>{if(control)UpdatePointer();};
  panel.LostFocus+=(s,e)=>ShowCursorAgain();
  status.AutoEllipsis=telemetry.AutoEllipsis=true;status.BackColor=telemetry.BackColor=barBg;
  status.ForeColor=barInk;status.TextAlign=ContentAlignment.MiddleLeft;
  telemetry.ForeColor=barDim;telemetry.TextAlign=ContentAlignment.MiddleRight;
  status.Visible=telemetry.Visible=false;Controls.Add(status);Controls.Add(telemetry);
  hideBar=Btn(this,"隐藏底栏",Variant.Toolbar,ToggleBar);
  hints.SetToolTip(hideBar,"隐藏或显示底栏    "+barShortcut+"\n也可右键托盘中的 MacCast 图标恢复");
  back=Btn(this,"返回设置",Variant.Toolbar,()=>{Release();if(full)Full(false);ShowLanding(true);});
  screen=Btn(this,"全屏",Variant.Toolbar,()=>{Full(true);Take();});
  landing.BackColor=bg;Controls.Add(landing);landing.Paint+=PaintHome;
  landing.BringToFront();addr=preview?"192.168.1.20":Addresses();
  hd=!File.Exists(Path.Combine(home,"2K"));
  disconnectBtn=Btn(landing,"断开直连",Variant.Secondary,Disconnect);
  retry=Btn(landing,"重启接收端",Variant.Secondary,()=>{if(stream){ShowLanding(false);Take();return;}StartEngine();});
  copyAddr=Btn(landing,"复制",Variant.Secondary,CopyAddress);
  UpdateAddress();
  pair=Btn(landing,"配对 Mac",Variant.Primary,()=>{
   if(linkFail!=""){StartLink();return;}
   if(paired){
    if(MessageBox.Show(this,"清除键鼠信任并断开控制连接？下次需要在两台电脑上重新配对。","忘记 Mac",MessageBoxButtons.YesNo,MessageBoxIcon.Question)==DialogResult.Yes){Release();Send("forget");}
   }else if(pairing){pairing=false;Send("cancel");RefreshState();}
   else Send("pair");
  });
  pair.BackColor=copyAddr.BackColor=card;
  quality=Btn(landing,"",Variant.Secondary,()=>{
   if(stream){MessageBox.Show(this,"请先在 Mac 上停止屏幕镜像，再切换清晰度。");return;}
   hd=!hd;
   try{
    string f=Path.Combine(home,"2K");if(!hd)File.WriteAllText(f,"");else File.Delete(f);
   }catch(IOException){}catch(UnauthorizedAccessException){}
   StartEngine();
  });
  clip=Check("共享文字剪贴板");clip.Checked=File.Exists(Path.Combine(home,"sync"));
  clip.CheckedChanged+=(s,e)=>{
   try{
    string f=Path.Combine(home,"sync");if(clip.Checked)File.WriteAllText(f,"");else File.Delete(f);
   }catch(IOException){}catch(UnauthorizedAccessException){}
   if(control)Sync();
  };
  login=Check("登录 Windows 时启动");
  quality.BackColor=card;
  disconnectBtn.TabIndex=0;retry.TabIndex=1;pair.TabIndex=2;copyAddr.TabIndex=3;
  clip.TabIndex=4;login.TabIndex=5;quality.TabIndex=6;
  hints.SetToolTip(clip,"仅同步纯文本（上限 256 KiB），复制密码前建议关闭");
  hints.SetToolTip(login,"登录 Windows 时自动在系统托盘启动");
  quality.AccessibleDescription="仅切换备用 AirPlay 清晰度";
  hints.SetToolTip(quality,"仅影响备用 AirPlay 清晰度；直连 2K 扩展屏固定 2560 × 1440");
  string command="\""+Application.ExecutablePath+"\" --tray";
  using(var k=Registry.CurrentUser.OpenSubKey(runKey)){login.Checked=k!=null&&string.Equals(k.GetValue("MacCast") as string,command,StringComparison.OrdinalIgnoreCase);}
  bool restoring=false;
  login.CheckedChanged+=(s,e)=>{
   if(restoring)return;
   try{using(var k=Registry.CurrentUser.CreateSubKey(runKey)){if(login.Checked)k.SetValue("MacCast",command);else k.DeleteValue("MacCast",false);}}
   catch(Exception ex){restoring=true;try{login.Checked=!login.Checked;}finally{restoring=false;}MessageBox.Show(this,ex.Message);}
  };
  ScaleControls();
  Resize+=(s,e)=>Arrange();Arrange();
  Deactivate+=(s,e)=>{barKey=false;Release();if(full&&Screen.AllScreens.Length<=1)Full(false);};
  tray.Icon=Icon;tray.Text="MacCast";tray.DoubleClick+=(s,e)=>Reveal();
  ContextMenuStrip menu=new ContextMenuStrip();
  menu.Items.Add("打开 MacCast",null,(s,e)=>Reveal());
  menu.Items.Add("切换全屏    "+shortcut,null,(s,e)=>Toggle());
  barMenu.Click+=(s,e)=>ToggleBar();
  menu.Items.Add(barMenu);
  disconnectItem.Click+=(s,e)=>Disconnect();
  menu.Items.Add(disconnectItem);
  menu.Items.Add("退出",null,(s,e)=>{closing=true;Close();});tray.ContextMenuStrip=menu;
  Shown+=(s,e)=>{
   if(preview){online=true;hot=true;RefreshState();return;}
   if(!pattern){
    NetworkChange.NetworkAddressChanged+=AddressChanged;
    tray.Visible=true;hot=RegisterHotKey(Handle,409,0x4003,77);Application.AddMessageFilter(this);StartLink();
   }
   StartEngine();timer.Interval=175;timer.Tick+=Tick;timer.Start();
   if(args.Contains("--tray"))Hide();
  };
  FormClosing+=(s,e)=>{
   if(!closing&&!preview&&!pattern&&e.CloseReason==CloseReason.UserClosing){Release();if(full)Full(false);Hide();e.Cancel=true;tray.ShowBalloonTip(2300,"MacCast",direct?"投屏仍在继续。右键托盘图标可断开直连投屏。":"接收端仍在运行。右键托盘图标可退出。",ToolTipIcon.Info);return;}
   Release();closed=true;timer.Stop();tray.Visible=false;tray.Dispose();hints.Dispose();if(hot)UnregisterHotKey(Handle,409);
   if(!preview&&!pattern)NetworkChange.NetworkAddressChanged-=AddressChanged;
   panel.Replace(null);if(direct)Shot.mc_reset();StopEngine();StopLink();SetThreadExecutionState(0x80000000);
  };
  FormClosed+=(s,e)=>{bodyFont.Dispose();captionFont.Dispose();telemetryFont.Dispose();};
 }
 void ToggleBar(){
  barHidden=barForced||!barHidden;barForced=false;
  if(!preview&&!pattern)try{
   string path=Path.Combine(home,"bar-hidden");
   if(barHidden)File.WriteAllText(path,"1");else File.Delete(path);
  }catch(IOException){}catch(UnauthorizedAccessException){}
  Arrange();
  if(panel.Visible&&GetForegroundWindow()==Handle)panel.Focus();
  panel.Invalidate();RefreshState();
 }
 void Arrange(){
  landing.SetBounds((ClientSize.Width-S(HomeWidth))/2,(ClientSize.Height-S(HomeHeight))/2,S(HomeWidth),S(HomeHeight));
  bool hide=full||(barHidden&&!barForced);
  int h=hide?0:S(56),w=ClientSize.Width;
  panel.SetBounds(0,0,w,Math.Max(1,ClientSize.Height-h));
  LayoutWarning();
  int y=panel.Bottom+S(12),gap=S(8);
  screen.SetBounds(w-S(96),y,S(80),S(32));
  back.SetBounds(screen.Left-gap-S(96),y,S(96),S(32));
  hideBar.SetBounds(back.Left-gap-S(96),y,S(96),S(32));
  bool showBar=stream&&!hide&&!landing.Visible;
  bool showStats=showBar&&w>=S(960);
  int labelHeight=Math.Max(0,h-1);
  telemetry.SetBounds(hideBar.Left-S(336),panel.Bottom+1,S(320),labelHeight);
  int right=showStats?telemetry.Left-S(12):hideBar.Left-S(16);
  status.SetBounds(S(32),panel.Bottom+1,Math.Max(1,right-S(32)),labelHeight);
  hideBar.Visible=back.Visible=screen.Visible=status.Visible=showBar;
  telemetry.Visible=showStats;
  barMenu.Text=(barHidden&&!barForced?"显示底栏":"隐藏底栏")+"    "+barShortcut;
  if(showBar)Invalidate(new Rectangle(0,panel.Bottom,w,h));
 }
 protected override void OnPaint(PaintEventArgs e){
  base.OnPaint(e);
  if(!status.Visible)return;
  Graphics g=e.Graphics;
  using(var b=new SolidBrush(barBg))g.FillRectangle(b,0,panel.Bottom,ClientSize.Width,S(56));
  using(var b=new SolidBrush(barLine))g.FillRectangle(b,0,panel.Bottom,ClientSize.Width,1);
  g.SmoothingMode=SmoothingMode.AntiAlias;
  Dot(g,barSignal,S(16),panel.Bottom+S(24),S(8));
 }
 void LayoutWarning(){
  int w=ClientSize.Width,textWidth=TextRenderer.MeasureText(warning.Text,warning.Font).Width;
  int width=Math.Min(w-S(48),Math.Max(S(320),textWidth+S(52)));
  warning.SetBounds((w-width)/2,S(14),width,S(38));
 }
 void WarnControl(string message){
  controlProblem=message;
  if(full){
   warning.Text=message;warning.Signal=ack==4||step==decodeFailure?coral:amber;
   LayoutWarning();warningUntil=DateTime.UtcNow.AddSeconds(4);
   warning.Visible=true;warning.BringToFront();warning.Invalidate();
  }else if(barHidden){barForced=true;Arrange();}
  RefreshState();
 }
 void ClearWarning(){
  warning.Visible=false;controlProblem="";
  if(barForced){barForced=false;Arrange();}
 }
 Rectangle R(int x,int y,int width,int height){return new Rectangle(S(x),S(y),S(width),S(height));}
 void PaintHome(object o,PaintEventArgs ev){
  Graphics g=ev.Graphics;Prepare(g);
  DrawHeader(g);
  bool alert=fail!=""||step!="";
  string title=pin!=""?"AirPlay 验证码   "+string.Join(" ",pin.ToCharArray()):
   direct?DirectTitle():stream?"正在通过 AirPlay 镜像 Mac":
   fail!=""?"AirPlay 接收端已停止":online?"准备接收 Mac 画面":"正在启动接收端";
  string help=pin!=""?"在 Mac 上输入这 4 位数字，完成 AirPlay 验证。":
   stream?"选择「返回画面」继续查看投屏，按 F11 切换全屏。":
   linkFail!=""?(fail!=""?"请分别重启接收端和控制服务。":"直连暂不可用，可在 Mac 的「屏幕镜像」中选择 MacCast。"):
   "在 Mac 菜单栏点「MC」→「开始直连投屏」，默认使用 2K 扩展屏。";
  using(var heading=F(alert?24:28,true))Caption(g,title,heading,ink,R(MarginX,alert?62:76,CardWidth,alert?30:36));
  Caption(g,help,alert?captionFont:bodyFont,dim,R(MarginX,alert?95:116,CardWidth,alert?18:20));
  if(alert){
   bool error=fail!=""||step==pairExpired||step.StartsWith("解码失败")||step.Contains("中断");
   Color signal=error?red:ochre;
   RoundBox(g,R(MarginX,118,CardWidth,32),6*z,error?Color.FromArgb(253,231,233):Color.FromArgb(255,244,206),Color.Empty);
   Caption(g,fail!=""?fail:step,bodyFont,signal,R(MarginX+12,118,CardWidth-24,32));
  }
  DrawConnection(g);
  DrawPreferences(g);
  string foot=hot?"全屏切换  "+shortcut+"     ·     底栏显隐  "+barShortcut:
   "全局快捷键被占用，请使用窗口按钮或 F11 切换全屏";
  Caption(g,foot,captionFont,hot?dim:ochre,R(MarginX,496,CardWidth,16),TextFormatFlags.HorizontalCenter);
 }
 void DrawHeader(Graphics g){
  // Monochrome display and projection mark.
  RoundBox(g,R(MarginX,26,28,20),4*z,Color.Empty,ink,2*z);
  using(var b=new SolidBrush(bg))g.FillRectangle(b,R(MarginX+5,42,18,6));
  using(var b=new SolidBrush(ink))g.FillPolygon(b,new[]{new Point(S(MarginX+14),S(39)),
    new Point(S(MarginX+6),S(48)),new Point(S(MarginX+22),S(48))});
  using(var logo=new Font("Segoe UI Semibold",20*z,FontStyle.Regular,GraphicsUnit.Pixel))
  using(var version=new Font("Segoe UI",12*z,FontStyle.Regular,GraphicsUnit.Pixel)){
   int x=S(MarginX+40);
   Caption(g,"MacCast",logo,ink,new Rectangle(x,S(21),S(120),S(28)));
   x+=TextWidth(g,"MacCast",logo)+S(8);
   Caption(g,"0.5.5",version,dim,new Rectangle(x,S(30),S(52),S(16)));
   x+=TextWidth(g,"0.5.5",version)+S(16);
   string label=direct?"直连投屏中":stream?"AirPlay 投屏中":fail!=""?"已停止":online?"AirPlay 已就绪":"正在启动";
   Color state=direct||stream?green:fail!=""?red:online?green:ochre;
   int width=TextWidth(g,label,captionFont);
   RoundBox(g,new Rectangle(x,S(24),width+S(36),S(24)),12*z,Color.FromArgb(20,state),Color.Empty);
   Dot(g,state,x+S(10),S(33),S(6));
   Caption(g,label,captionFont,state,new Rectangle(x+S(22),S(24),width+S(4),S(24)));
  }
 }
 void DrawGroup(Graphics g,int top,int rows,int rowHeight){
  var bounds=R(MarginX,top,CardWidth,rows*rowHeight);
  bounds.Offset(0,1);
  RoundBox(g,bounds,8*z,Color.FromArgb(12,Color.Black),Color.Empty);
  bounds.Offset(0,-1);
  RoundBox(g,bounds,8*z,card,cardBorder);
  using(var b=new SolidBrush(divider))
   for(int i=1;i<rows;i++)g.FillRectangle(b,S(MarginX+20),S(top+i*rowHeight),S(CardWidth-40),1);
 }
 void DrawConnection(Graphics g){
  DrawGroup(g,ConnectionY,2,56);
  string title=linkFail!=""?linkFail:pairing?(addr==""?"等待配对，请先连接局域网":"等待配对，请在 Mac「连接 Windows…」中输入下方地址"):
   peer!=""?(access?"控制通道已连接  ·  "+peer:"已连接 "+peer+"，请在 Mac 上授予辅助功能权限"):
   paired?"已配对，等待 Mac 连接":"用 Windows 键鼠操作 Mac";
  Color state=linkFail!=""?red:pairing?ochre:peer==""?Color.Gray:access?green:ochre;
  int left=MarginX+20;
  Dot(g,state,S(left),S(ConnectionY+24),S(8));
  Caption(g,title,bodyFont,ink,R(left+20,ConnectionY,CardWidth-188,56));
  Caption(g,"本机局域网地址",bodyFont,ink,R(left,ConnectionY+56,132,56));
  using(var ip=addr==""?F(14):Mono(15))
   Caption(g,addr==""?"未检测到 IPv4 地址":addr.Replace("   /   "," / "),ip,addr==""?dim:ink,
    R(left+140,ConnectionY+56,CardWidth-268,56),TextFormatFlags.Right);
 }
 void DrawPreferences(Graphics g){
  DrawGroup(g,PreferencesY,3,RowHeight);
  DrawSetting(g,0,clip.Text,"仅同步纯文本，复制密码前建议关闭");
  DrawSetting(g,1,login.Text,"登录后在系统托盘静默运行");
  DrawSetting(g,2,"备用 AirPlay 清晰度","仅影响 AirPlay，直连 2K 扩展屏固定为 2560 × 1440");
 }
 void DrawSetting(Graphics g,int row,string title,string description){
  int y=PreferencesY+row*RowHeight,x=MarginX+56;
  using(var p=new Pen(Color.FromArgb(65,65,65),1.5f*z)){
   p.StartCap=p.EndCap=LineCap.Round;
   int a=MarginX+20,b=y+22;
   if(row==0){
    RoundBox(g,R(a+3,b+2,14,17),2*z,Color.Empty,p.Color,p.Width);
    RoundBox(g,R(a+6,b,8,5),2*z,card,p.Color,p.Width);
    g.DrawLine(p,S(a+7),S(b+10),S(a+13),S(b+10));
    g.DrawLine(p,S(a+7),S(b+14),S(a+11),S(b+14));
   }else if(row==1){
    g.DrawArc(p,R(a+2,b+2,16,16),-55,290);
    g.DrawLine(p,S(a+10),S(b+1),S(a+10),S(b+9));
   }else{
    RoundBox(g,R(a,b+2,20,13),2*z,Color.Empty,p.Color,p.Width);
    g.DrawLine(p,S(a+10),S(b+15),S(a+10),S(b+18));
    g.DrawLine(p,S(a+6),S(b+18),S(a+14),S(b+18));
   }
  }
  Caption(g,title,bodyFont,ink,R(x,y+12,CardWidth-240,20));
  Caption(g,description,captionFont,dim,R(x,y+36,CardWidth-240,16));
 }
 void RefreshState(){
  disconnectItem.Enabled=disconnectBtn.Visible=direct;
  pair.Text=linkFail!=""?"重启控制服务":paired?"忘记配对":pairing?"取消配对":"配对 Mac";pair.Enabled=true;
  ((RoundedButton)pair).Kind=!stream&&(linkFail!=""||(!paired&&!pairing))?Variant.Primary:Variant.Secondary;
  ((RoundedButton)retry).Kind=stream?Variant.Primary:Variant.Secondary;
  retry.Text=stream?"返回画面":"重启接收端";
  quality.Text=hd?"1080p · 切至 2K":"2K · 切至 1080p";
  copyAddr.Enabled=addr!="";
  string controlText=!ackSupported?"旧版 Mac · 已发送控制请求，请更新到 0.5.5":ack==0?"等待 Mac 确认控制":ack==1?"Mac 已允许控制":ack==2?"Mac 已收到输入":ack==3?"Mac 光标已响应":"光标未就位，请重新点击画面";
  status.Text=controlProblem!=""?controlProblem:step!=""?step:control?controlText:peer==""?"仅镜像 · 返回设置可配对键鼠":!access?"在 Mac 辅助功能中移除旧版，再添加新版":peer!=air?"投屏来源与配对地址不一致，已暂停控制":"点击画面开始控制 Mac";
  barSignal=controlProblem!=""||step==decodeFailure||step.StartsWith("解码失败")?coral:
   step!=""||(peer!=""&&(!access||peer!=air))?amber:control&&(!ackSupported||ack==3)?mint:barDim;
  status.ForeColor=barSignal==coral||barSignal==amber?barSignal:barInk;
  telemetry.Text=stream?StreamStats():"";
  if(status.Visible)Invalidate(new Rectangle(0,panel.Bottom,ClientSize.Width,ClientSize.Height-panel.Bottom));
  Text="MacCast 0.5.5 · "+(stream&&barHidden&&!barForced&&!full&&!landing.Visible?"Ctrl+Alt+B 显示底栏 · ":"")+
   (direct?sourceName+" · "+vw+" × "+vh+" · "+codec+" · "+fps:painted?vw+" × "+vh+" · 已绘制":step!=""?step:online?"等待镜像":"接收端");
  landing.Invalidate();
 }
 void ShowLanding(bool yes){landing.Visible=yes;panel.Visible=!yes;if(yes){RefreshAddresses();landing.BringToFront();}else panel.BringToFront();Arrange();RefreshState();}
 void Reveal(){RefreshAddresses();Show();if(WindowState==FormWindowState.Minimized)WindowState=FormWindowState.Normal;Activate();}
 void Full(bool on){
  if(!on)warning.Visible=false;
  if(full==on)return;
  if(on){prior=WindowState;restore=prior==FormWindowState.Normal?Bounds:RestoreBounds;Rectangle b=Screen.FromControl(this).Bounds;WindowState=FormWindowState.Normal;full=true;FormBorderStyle=FormBorderStyle.None;if(pattern)b.Location=new Point(-30000,-30000);Bounds=b;}
  else{full=false;FormBorderStyle=FormBorderStyle.Sizable;Bounds=restore;if(prior==FormWindowState.Maximized)WindowState=prior;}
  Arrange();
 }
 void Toggle(){
  if(full){Release();Full(false);WindowState=FormWindowState.Minimized;return;}
  Reveal();if(stream){ShowLanding(false);Full(true);Take();}
 }
 protected override void WndProc(ref Message m){
  if(m.Msg==0x312&&m.WParam.ToInt32()==409){Toggle();return;}
  if(m.Msg==0x02E0&&login!=null){
   RECT r=(RECT)Marshal.PtrToStructure(m.LParam,typeof(RECT));
   var suggested=Rectangle.FromLTRB(r.left,r.top,r.right,r.bottom);
   var monitor=Screen.FromRectangle(suggested);
   SetScale(m.WParam.ToInt32()&65535,monitor.WorkingArea);
   ScaleControls();Bounds=full?monitor.Bounds:suggested;
   Arrange();landing.Invalidate();panel.Invalidate();UpdatePointer();
   return;
  }
  base.WndProc(ref m);
 }
 bool StopLink(){
  if(link==null)return true;
  if(outgoing!=null)outgoing.CompleteAdding();
  try{
   if(!link.WaitForExit(300)){Kill(link);if(!link.WaitForExit(1000))return false;}
  }catch(InvalidOperationException){}
  if(writerThread!=null&&writerThread.IsAlive&&!writerThread.Join(1000))return false;
  if(mediaThread!=null&&mediaThread.IsAlive&&!mediaThread.Join(1000))return false;
  writerThread=mediaThread=null;
  if(outgoing!=null)outgoing.Dispose();
  outgoing=null;link.Dispose();link=null;
  Interlocked.Increment(ref networkEpoch);
  Shot stale=Interlocked.Exchange(ref pending,null);if(stale!=null)stale.Dispose();
  return true;
 }
 void LinkStopped(string reason){
  linkFail=reason;ClearWarning();Release();pairing=access=false;peer="";
  if(direct)EndDirect("直连中断，请重新连接");
  StopLink();RefreshState();
 }
 void StartLink(){
  if(!StopLink()){linkFail="控制服务尚未退出，请稍后重试";RefreshState();return;}
  linkFail="";paired=pairing=access=false;peer="";
  if(step==pairExpired||step=="直连中断，请重新连接")step="";
  try{
   Process owner=link=Run("Link.exe","",true,LinkLine);
   var queue=outgoing=new BlockingCollection<string>();
   var writer=new StreamWriter(owner.StandardInput.BaseStream,new UTF8Encoding(false)){AutoFlush=true};
   writerThread=new Thread(()=>{
    try{using(writer)foreach(string s in queue.GetConsumingEnumerable()){
     writer.WriteLine(s);
    }}catch(Exception){UI(()=>{if(link==owner)LinkStopped("键鼠发送失败，请重启控制服务");});}
   });
   writerThread.IsBackground=true;writerThread.Start();
   Stream pipe=owner.StandardError.BaseStream;
   mediaThread=new Thread(()=>ReadMedia(pipe,owner));
   mediaThread.IsBackground=true;mediaThread.Start();
  }catch{LinkStopped("控制服务启动失败，请重新解压");}
  RefreshState();
 }
 void Send(string s){if(!closed&&outgoing!=null&&!outgoing.IsAddingCompleted)outgoing.Add(s);}
 void StopEngine(){
  Process old=engine;engine=null;
  if(old!=null){Kill(old);old.Dispose();}
 }
 void StartEngine(){
  Release();StopEngine();stream=online=false;painted=false;air=pin=fail=step="";ShowLanding(true);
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
   if(channel){LinkStopped("键鼠服务停止，请检查端口 47632");return;}
   int code=p.ExitCode;engine=null;p.Dispose();
   EndStream();online=false;fail="接收端已停止，请重启接收端  ("+code+")";
   RefreshState();
  }});
  try{p.Start();p.BeginOutputReadLine();if(!channel)p.BeginErrorReadLine();return p;}
  catch{Kill(p);p.Dispose();throw;}
 }
 void UI(Action a){try{if(!closed)BeginInvoke(a);}catch(InvalidOperationException){}}
 void EndStream(){ClearWarning();Release();if(full)Full(false);air=step="";if(stream)pin="";painted=stream=false;ShowLanding(true);SetThreadExecutionState(0x80000000);}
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
 bool ackSupported,streamCursorSupported;
 const string pairExpired="配对已超时或对端已取消，请重试";
 int ack;
 string controlProblem="";
 Stopwatch waiting=new Stopwatch();
 void LinkLine(string v){
  var a=v.Split(' ');
  switch(a[0]){
   case "LISTEN":
    paired=a.Length>1&&a[1]=="true";
    if(pairing&&!paired)step=pairExpired;
    pairing=false;break;
   case "PAIR":if(step==pairExpired)step="";pairing=true;RefreshAddresses();break;
   case "CANCEL":if(pairing)step=pairExpired;pairing=false;break;
   case "CHECK":
    if(a.Length==3&&pairing){
     Reveal();
     string msg="Mac 上也显示 "+a[1]+" 吗？\n\n仅在两边一致时确认，允许与 "+a[2]+" 建立键鼠连接。";
     bool yes=MessageBox.Show(this,msg,"MacCast 配对确认",MessageBoxButtons.YesNo,MessageBoxIcon.Question,MessageBoxDefaultButton.Button2)==DialogResult.Yes;
     if(pairing){
      if(!yes)pairing=false;
      Send(yes?"yes "+a[1]:"cancel");
     }
    }break;
   case "ON":if(step==pairExpired)step="";ClearWarning();ackSupported=streamCursorSupported=false;paired=true;pairing=false;peer=a[1];access=false;break;
   case "OFF":ClearWarning();Release();if(direct)EndDirect("直连中断，请重新连接");access=false;peer="";break;
   case "input_v4":ackSupported=true;break;
   case "cursor_stream":streamCursorSupported=true;localCursor=false;break;
   case "focus_ok":if(control&&ack==0)ack=1;break;
   case "input_ok":if(control&&ack<=1){ack=2;UpdatePointer();}break;
   case "cursor_ok":if(control){ack=3;ClearWarning();UpdatePointer();}break;
   case "cursor_failed":if(control){ack=4;ShowCursorAgain();WarnControl("光标未就位，请重新点击画面");}break;
   case "access":access=true;break;
   case "denied":ClearWarning();Release();access=false;break;
   case "clip":if(control&&clip.Checked&&a.Length==2){try{
    byte[] bytes=Convert.FromBase64String(a[1]);if(bytes.Length>0&&bytes.Length<=262144){Clipboard.SetText(Encoding.UTF8.GetString(bytes));sequence=GetClipboardSequenceNumber();}
   }catch{}}return;
   case "ERROR":LinkStopped("键鼠服务不可用，请检查端口或配对目录");break;
  }RefreshState();
 }
 void Tick(object sender,EventArgs e){
  SampleRates();
  if(copiedUntil!=DateTime.MinValue&&DateTime.UtcNow>=copiedUntil){
   copyAddr.Text="复制";copiedUntil=DateTime.MinValue;
  }
  if(warning.Visible&&DateTime.UtcNow>=warningUntil)warning.Visible=false;
  if(control&&ackSupported&&ack==0&&waiting.ElapsedMilliseconds>2500){
   Release();WarnControl("Mac 未确认控制，已暂停键鼠。请点击画面重试");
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
 Rectangle VideoBounds(){
  double scale=Math.Min(panel.Width/(double)vw,panel.Height/(double)vh);
  int w=(int)(vw*scale+0.5),h=(int)(vh*scale+0.5);
  return new Rectangle((panel.Width-w)/2,(panel.Height-h)/2,w,h);
 }
 void UpdatePointer(){SetPointer(VideoBounds().Contains(panel.PointToClient(Cursor.Position)));}
 void SetPointer(bool inside){
  bool awaitingCursor=ackSupported&&(direct&&streamCursorSupported?ack!=3:ack==0||ack==4);
  if(!inside||!control||!panel.Focused||(direct&&localCursor)||awaitingCursor){
   ShowCursorAgain();return;
  }
  if(!hideCursor){Cursor.Hide();hideCursor=true;}
 }
 void ShowCursorAgain(){if(hideCursor){Cursor.Show();hideCursor=false;}}
 void Release(){
  ShowCursorAgain();lShift=rShift=lCtrl=rCtrl=lAlt=rAlt=false;
  if(!control)return;control=false;panel.Capture=false;Send("blur");RefreshState();
 }
 void Take(){
  if(!stream||landing.Visible||!painted)return;
  ClearWarning();
  panel.Focus();if(!access||peer==""||air!=peer||!panel.Focused||control)return;
  ImmAssociateContext(panel.Handle,IntPtr.Zero);
  controlProblem="";ack=0;waiting.Restart();control=true;
  Send(direct&&streamCursorSupported?"focus_cursor":"focus");Sync();UpdatePointer();RefreshState();
 }
 bool MoveTo(Point pt){
  Rectangle video=VideoBounds();
  bool inside=video.Contains(pt);
  SetPointer(inside);
  if((!inside&&!panel.Capture)||video.Width==0||video.Height==0)return false;
  double x=(pt.X-video.X)/(double)Math.Max(1,video.Width-1),y=(pt.Y-video.Y)/(double)Math.Max(1,video.Height-1);
  Send("m "+Norm(x)+" "+Norm(y));return true;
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
  bool repeat=(msg.LParam.ToInt64()&0x40000000)!=0;
  if(key==122){
   if(down&&!repeat){if(full){Full(false);if(control)panel.Focus();UpdatePointer();}else{Full(true);Take();}}
   return true;
  }
  if(BarChord(key,down,Control.ModifierKeys,repeat))return true;
  if(!control||!panel.Focused)return false;
  bool right=(msg.LParam.ToInt64()&0x1000000)!=0;
  if(key==16)key=((msg.LParam.ToInt64()>>16)&255)==54?161:160;
  if(key==17)key=right?163:162;
  if(key==18)key=right?165:164;
  switch(key){
   case 160:lShift=down;break;case 161:rShift=down;break;
   case 162:lCtrl=down;break;case 163:rCtrl=down;break;
   case 164:lAlt=down;break;case 165:rAlt=down;break;
  }
  bool ctrl=lCtrl||rCtrl,alt=lAlt||rAlt,shift=lShift||rShift;
  if(key==9&&alt||key==115&&alt||key==91||key==92){Release();return false;}
  if(key==77&&ctrl&&alt){if(!hot&&down)Toggle();return true;}
  if(key==27&&ctrl&&shift&&down){Release();if(full)Full(false);return true;}
  if(key==86&&lCtrl&&clip.Checked&&down&&sequence!=GetClipboardSequenceNumber())ClipboardOut();
  Send("k "+key+(down?" 1":" 0"));return true;
 }
 [STAThread]static void Main(string[] args){
  try{if(!SetProcessDpiAwarenessContext((IntPtr)(-4)))SetProcessDPIAware();}
  catch(EntryPointNotFoundException){SetProcessDPIAware();}
  Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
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
