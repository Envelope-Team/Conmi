using System;
using System.IO;
using System.Linq;
using System.Diagnostics;
using System.Collections.Generic;
using System.Web.Script.Serialization;
namespace Conmi.ScreenTime {
 internal class DiscoveryResult {public List<AppInfo> Apps {get;set;} public List<string> Warnings {get;set;}}
 internal static class Discovery {
  internal static DiscoveryResult Run(){string script=Path.Combine(AppDomain.CurrentDomain.BaseDirectory,"Discover.ps1");if(!File.Exists(script))throw new FileNotFoundException("Discover.ps1 missing");var start=new ProcessStartInfo(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.System),"WindowsPowerShell\\v1.0\\powershell.exe"),"-NoProfile -NonInteractive -ExecutionPolicy Bypass -File \""+script+"\""){UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true,StandardOutputEncoding=System.Text.Encoding.UTF8};using(var p=Process.Start(start)){var output=p.StandardOutput.ReadToEndAsync();var error=p.StandardError.ReadToEndAsync();if(!p.WaitForExit(60000)){p.Kill();throw new IOException("Discovery timed out (only owned helper stopped)");}if(p.ExitCode!=0)throw new IOException(error.Result);var result=new JavaScriptSerializer{MaxJsonLength=8*1024*1024}.Deserialize<DiscoveryResult>(output.Result);if(result==null||result.Apps==null)throw new IOException("Invalid discovery output");foreach(var a in result.Apps)a.Protected=WindowsMonitor.IsProtected(a.Path);return result;}}
  internal static void Merge(State s,AppInfo a){if(a==null||String.IsNullOrEmpty(a.Id))return;var old=s.Apps.FirstOrDefault(x=>x.Id==a.Id);if(old==null)s.Apps.Add(a);else{if(String.IsNullOrEmpty(old.Path))old.Path=a.Path;if(String.IsNullOrEmpty(old.Icon))old.Icon=a.Icon;old.Protected=old.Protected||a.Protected;}}
 }
}
