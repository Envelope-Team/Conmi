using System;
using System.IO;
using System.Text;
using System.Diagnostics;
using System.Runtime.InteropServices;
namespace Conmi.ScreenTime {
 internal static class WindowsMonitor {
  [StructLayout(LayoutKind.Sequential)]struct LastInput {public uint Size,Time;}
  [DllImport("user32.dll")]static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")]static extern IntPtr GetShellWindow();
  [DllImport("user32.dll")]static extern IntPtr GetDesktopWindow();
  [DllImport("user32.dll")]static extern uint GetWindowThreadProcessId(IntPtr window,out uint pid);
  [DllImport("user32.dll")]static extern bool GetLastInputInfo(ref LastInput input);
  [DllImport("kernel32.dll")]static extern IntPtr OpenProcess(uint access,bool inherit,uint pid);
  [DllImport("kernel32.dll",CharSet=CharSet.Unicode)]static extern bool QueryFullProcessImageName(IntPtr process,uint flags,StringBuilder path,ref uint size);
  [DllImport("kernel32.dll",CharSet=CharSet.Unicode)]static extern int GetApplicationUserModelId(IntPtr process,ref uint size,StringBuilder value);
  [DllImport("kernel32.dll")]static extern bool CloseHandle(IntPtr handle);
  [DllImport("user32.dll")]static extern IntPtr OpenInputDesktop(uint flags,bool inherit,uint access);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)]static extern bool GetUserObjectInformation(IntPtr obj,int index,StringBuilder name,uint length,out uint needed);
  [DllImport("user32.dll")]static extern bool CloseDesktop(IntPtr desktop);
  [DllImport("wtsapi32.dll")]static extern bool WTSQuerySessionInformation(IntPtr server,int session,int info,out IntPtr buffer,out uint bytes);
  [DllImport("wtsapi32.dll")]static extern void WTSFreeMemory(IntPtr buffer);
  static bool Connected(){IntPtr b;uint n;if(!WTSQuerySessionInformation(IntPtr.Zero,Process.GetCurrentProcess().SessionId,8,out b,out n))return false;try{return n>=4&&Marshal.ReadInt32(b)==0;}finally{WTSFreeMemory(b);}}
  delegate bool EnumProc(IntPtr hwnd,IntPtr param);
  [DllImport("user32.dll")]static extern bool EnumChildWindows(IntPtr window,EnumProc callback,IntPtr param);
  internal static string Identity(string path,string aumid){return !String.IsNullOrEmpty(aumid)&&aumid.Contains("!")?"aumid:"+aumid.ToLowerInvariant():"exe:"+System.IO.Path.GetFullPath(path).ToLowerInvariant();}
  internal static bool IsProtected(string path){string n=System.IO.Path.GetFileName(path).ToLowerInvariant();return String.IsNullOrEmpty(path)||path.StartsWith(@"\\")||path.StartsWith(Environment.GetFolderPath(Environment.SpecialFolder.Windows)+"\\",StringComparison.OrdinalIgnoreCase)||path.StartsWith(AppDomain.CurrentDomain.BaseDirectory,StringComparison.OrdinalIgnoreCase)||n.StartsWith("conmi")||n.Contains("rescue")||n.Contains("defender")||n=="msmpeng.exe"||n=="securityhealthsystray.exe"||n=="taskmgr.exe"||n=="powershell.exe"||n=="cmd.exe"||n=="regedit.exe";}
  internal static AppInfo ProcessApp(uint pid){IntPtr h=OpenProcess(0x1000,false,pid);if(h==IntPtr.Zero)return null;try{var b=new StringBuilder(32768);uint len=(uint)b.Capacity;if(!QueryFullProcessImageName(h,0,b,ref len))return null;string path=b.ToString(),aumid="";uint count=0;int result=GetApplicationUserModelId(h,ref count,null);if(result==122&&count>0&&count<4096){var name=new StringBuilder((int)count);if(GetApplicationUserModelId(h,ref count,name)==0)aumid=name.ToString();}string title=System.IO.Path.GetFileNameWithoutExtension(path);try{if(path.StartsWith(@"\\"))throw new IOException("Network metadata skipped");var info=FileVersionInfo.GetVersionInfo(path);if(!String.IsNullOrWhiteSpace(info.FileDescription))title=info.FileDescription;}catch{}return new AppInfo{Id=Identity(path,aumid),Path=path,Name=title,Source="Observed foreground",Protected=IsProtected(path)};}finally{CloseHandle(h);}}
  internal static bool RecentlyUsed() {
      var input=new LastInput{Size=(uint)Marshal.SizeOf(typeof(LastInput))};
      return !GetLastInputInfo(ref input) || unchecked((uint)Environment.TickCount-input.Time)<60000;
  }
  internal static bool InteractiveDesktop(){if(!Connected())return false;IntPtr h=OpenInputDesktop(0,false,1);if(h==IntPtr.Zero)return false;try{uint needed;var name=new StringBuilder(256);return GetUserObjectInformation(h,2,name,512,out needed)&&name.ToString()=="Default";}finally{CloseDesktop(h);}}
  internal static Observation Read(bool enabled,bool sessionActive){return Read(enabled,sessionActive,IntPtr.Zero,0,false);}
  internal static Observation Read(bool enabled,bool sessionActive,IntPtr eventWindow,double age,bool fromEvent){var r=new Observation();if(!enabled||!sessionActive||!InteractiveDesktop())return r;var input=new LastInput{Size=(uint)Marshal.SizeOf(typeof(LastInput))};if(!GetLastInputInfo(ref input))return r;r.IdleMilliseconds=unchecked((uint)Environment.TickCount-input.Time);r.IdleMilliseconds=Math.Max(0,r.IdleMilliseconds-(long)(age*1000));var hwnd=fromEvent?eventWindow:GetForegroundWindow();if(hwnd==IntPtr.Zero||hwnd==GetShellWindow()||hwnd==GetDesktopWindow())return r;uint pid;GetWindowThreadProcessId(hwnd,out pid);if(pid==(uint)Process.GetCurrentProcess().Id)return r;AppInfo app=ProcessApp(pid);if(app!=null&&System.IO.Path.GetFileName(app.Path).Equals("ApplicationFrameHost.exe",StringComparison.OrdinalIgnoreCase)){AppInfo child=null;EnumProc callback=delegate(IntPtr w,IntPtr unused){uint cp;GetWindowThreadProcessId(w,out cp);if(cp!=pid){var x=ProcessApp(cp);if(x!=null&&x.Id.StartsWith("aumid:")){child=x;return false;}}return true;};EnumChildWindows(hwnd,callback,IntPtr.Zero);app=child;}if(app!=null){r.App=app;r.Active=true;}return r;}
 }
}
