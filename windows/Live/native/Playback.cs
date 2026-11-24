using System;
using System.Diagnostics;
using System.IO;
using System.Threading;

namespace Conmi.ScreenTime {
 internal static class Playback {
    static readonly object gate = new object();
    static long nextPoll, lastReport;
    static bool playing, pending;
    static Process helper;
    static readonly Stopwatch clock=Stopwatch.StartNew();
    public static bool ActiveOrUnavailable() {
        lock(gate){
            long now=clock.ElapsedMilliseconds;
            if(!pending && now>=nextPoll){
                pending=true;nextPoll=now+5000;
                ThreadPool.QueueUserWorkItem(delegate { Sample(); });
            }
            return lastReport==0 || now-lastReport>12000 || playing;
        }
    }
    static void Sample(){
        try {
            if(helper==null || helper.HasExited){
                if(helper!=null)helper.Dispose();
                var script=Path.Combine(AppDomain.CurrentDomain.BaseDirectory,"Playback.ps1");
                helper=Process.Start(new ProcessStartInfo(Path.Combine(Environment.SystemDirectory,@"WindowsPowerShell\v1.0\powershell.exe"),
                    "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File \""+script+"\""){
                    UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true});
                helper.BeginErrorReadLine();
            }
            helper.StandardInput.WriteLine("sample");
            var response=helper.StandardOutput.ReadLineAsync();
            if(!response.Wait(6500)){helper.Kill();return;}
            if(response.Result!="0" && response.Result!="1")return;
            lock(gate){playing=response.Result=="1";lastReport=clock.ElapsedMilliseconds;}
        }catch(InvalidOperationException){}catch(IOException){}catch(System.ComponentModel.Win32Exception){}
        catch(AggregateException){}
        finally {lock(gate){pending=false;if(lastReport==0 || clock.ElapsedMilliseconds-lastReport>12000)nextPoll=clock.ElapsedMilliseconds+60000;}}
    }
 }
}

