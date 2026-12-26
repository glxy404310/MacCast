using System;
using System.Reflection;
using System.IO;
using System.Drawing;
using System.Windows.Forms;
class Check{
 [System.Runtime.InteropServices.DllImport("user32.dll")]
 static extern uint MsgWaitForMultipleObjectsEx(uint count,IntPtr handles,uint ms,uint wakeMask,uint flags);
 [STAThread]static int Main(){
  Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
  var t=Assembly.LoadFrom(Path.GetFullPath("MacCast.exe")).GetType("MacCast");
  var f=(Form)Activator.CreateInstance(t,new object[]{new string[]{"--preview"}});
  var flags=BindingFlags.Instance|BindingFlags.NonPublic;
  Func<string,object> field=n=>t.GetField(n,flags).GetValue(f);
  f.ShowInTaskbar=false;f.StartPosition=FormStartPosition.Manual;f.Location=new Point(-30000,-30000);f.Show();f.ClientSize=new Size(2560,1495);
  t.GetMethod("StartLink",flags).Invoke(f,null);
  var end=DateTime.UtcNow.AddSeconds(16);
  int seen=0,loops=0;bool confirmed=false,revoked=false;
  var panelView=(Control)field("panel");
  var target=new Bitmap(1,1);
  var sample=t.GetMethod("SampleRates",flags);
  var submit=t.GetMethod("Send",flags);
  ((CheckBox)field("clip")).Checked=false;
  string last="";int lastFrame=-1;
  
  while(DateTime.UtcNow<end){
   MsgWaitForMultipleObjectsEx(0,IntPtr.Zero,3,0x04ff,4);Application.DoEvents();
   if(panelView.Width<2||panelView.Height<2||f.WindowState==FormWindowState.Minimized)continue;
   if((bool)field("direct")){
    if((int)field("directFrames")==lastFrame){
     if(target.Width!=panelView.Width||target.Height!=panelView.Height){
      target.Dispose();target=new Bitmap(panelView.Width,panelView.Height);
     }
     var current=panelView.GetType().GetField("current",flags).GetValue(panelView);
     if(current!=null&&!(bool)current.GetType().GetField("shown").GetValue(current))
      panelView.DrawToBitmap(target,new Rectangle(Point.Empty,target.Size));
    }
    lastFrame=(int)field("directFrames");
    if(++loops%6==0)sample.Invoke(f,null);
    if(f.Text!=last){last=f.Text;Console.WriteLine("title="+last);}
    if(!confirmed&&(int)field("ack")==3){
     var move=t.GetMethod("MoveTo",flags);
     var center=new Point(panelView.Width/2,panelView.Height/2);
     Action<Point,bool> check=(pt,hidden)=>{
      move.Invoke(f,new object[]{pt});
      if((bool)field("hideCursor")!=hidden)throw new Exception("pointer visibility at "+pt+" expected hidden="+hidden);
     };
     bool modern=(string)field("codec")!="JPEG";
     bool native=(bool)field("streamCursorSupported");
     bool hide=!modern||native;
     // A real rate probe may have arrived already on a fast stream.
     check(center,!(bool)field("localCursor"));
     if(modern){
      var mark=new byte[10];mark[8]=120;mark[9]=1;
      t.GetMethod("EchoMedia",flags).Invoke(f,new object[]{mark,field("networkEpoch")});
      if((bool)field("hideCursor")!=hide)throw new Exception("rate echo changed pointer mode");
     }
     check(new Point(-1,center.Y),false);
     check(center,hide);
     panelView.Capture=true;
     try{
      check(new Point(center.X,panelView.Height),false);
      check(center,hide);
     }finally{panelView.Capture=false;}
     ((Button)field("back")).Focus();
     if((bool)field("hideCursor"))throw new Exception("pointer hidden outside panel focus");
     panelView.Focus();
     check(center,hide);
     var line=t.GetMethod("LinkLine",flags);
     if(native){
      var ack=t.GetField("ack",flags);
      foreach(int state in new[]{0,1,2}){ack.SetValue(f,state);check(center,false);}
     }
     var toggle=t.GetMethod("ToggleBar",flags);
     toggle.Invoke(f,null);
     line.Invoke(f,new object[]{"cursor_failed"});
     if(!(bool)field("barHidden")||!(bool)field("barForced")||!((Button)field("hideBar")).Visible)
      throw new Exception("cursor warning did not preserve hidden toolbar setting");
     check(center,false);
     line.Invoke(f,new object[]{"cursor_ok"});
     if(!(bool)field("barHidden")||(bool)field("barForced")||((Button)field("hideBar")).Visible)
      throw new Exception("cursor recovery did not restore hidden toolbar");
     toggle.Invoke(f,null);
     if(!modern)check(new Point(0,center.Y),false);
     check(center,hide);
     Console.WriteLine("cursor negotiation, echo, drag, focus, exit, reentry and recovery OK, native="+native);
     confirmed=true;
    }
    if(confirmed&&!(bool)field("access")&&!(bool)field("control")){
     if((bool)field("hideCursor"))throw new Exception("pointer hidden after access revoked");
     revoked=true;
    }
   }
   var count=(int)field("directFrames");
   if((bool)field("direct")&&count>=4&&seen==0){
    Control panel=(Control)field("panel");using(Bitmap bmp=new Bitmap(panel.Width,panel.Height)){
     panel.DrawToBitmap(bmp,new Rectangle(0,0,bmp.Width,bmp.Height));
     var a=bmp.GetPixel(bmp.Width/4,bmp.Height/2);var b=bmp.GetPixel(3*bmp.Width/4,bmp.Height/2);
     if(a.R>200&&b.B>200){
      var button=(Button)field("hideBar");
      var menu=(ToolStripMenuItem)field("barMenu");
      int oldHeight=panel.Height;
      if(!button.Visible||!((ToolStripMenuItem)field("disconnectItem")).Enabled)throw new Exception("toolbar missing");
      button.PerformClick();
      if(panel.Height!=f.ClientSize.Height||button.Visible||!menu.Text.Contains("显示底栏"))throw new Exception("toolbar did not hide");
      menu.PerformClick();
      if(panel.Height!=oldHeight||!button.Visible||!menu.Text.Contains("隐藏底栏"))throw new Exception("toolbar did not restore");
      var chord=t.GetMethod("BarChord",flags);
      Action<bool,bool> bar=(down,repeat)=>chord.Invoke(f,new object[]{66,down,Keys.Control|Keys.Alt,repeat});
      bar(true,false);bar(true,true);bar(false,false);
      if(button.Visible||panel.Height!=f.ClientSize.Height)throw new Exception("shortcut repeat");
      bar(true,false);bar(false,false);
      if(!button.Visible||panel.Height!=oldHeight)throw new Exception("shortcut did not restore");
      Console.WriteLine("toolbar button, tray and Ctrl+Alt+B OK, video height "+oldHeight+"/"+f.ClientSize.Height);
      seen=1;
      t.GetMethod("Take",flags).Invoke(f,null);
      foreach(string s in new string[]{"m 100 200","b 0 1","b 0 0","k 65 1","k 65 0"})submit.Invoke(f,new object[]{s});
     }
     Console.WriteLine("frame="+count+" red_left="+a.R+" blue_right="+b.B+" size="+field("vw")+"x"+field("vh")+" status="+f.Text);
    }
   }
   if(seen==1&&!(bool)field("direct")){Console.WriteLine("released viewer, distinct paints="+count+" gpu="+field("gpuFrames")+" ack="+confirmed+" revoked="+revoked);target.Dispose();f.Close();return confirmed&&revoked?0:2;}
  }
  Console.WriteLine("failed: "+f.Text+" "+field("linkFail")+" seen="+seen+" frames="+field("directFrames"));f.Close();return 1;
 }
}

