using System;
using System.Diagnostics;
using System.DirectoryServices;
using System.Runtime.InteropServices;
using System.Security.Principal;
using System.ServiceProcess;
using System.Threading;
using Microsoft.Win32;

namespace Conmi.Strict {
 internal class Guard : ServiceBase {
    const string Key = @"SOFTWARE\Conmi\Strict16";
    const string Account = "ConmiDaily";
    const string ServiceId = "ConmiDailyGuard";
    Timer timer;
    readonly object gate = new object();
    StrictClock clock;
    string owner;
    int graceSession = -1;
    long reachedAt;
    long nextCharge;
    readonly Stopwatch elapsed = Stopwatch.StartNew();

    [DllImport("kernel32")] static extern int WTSGetActiveConsoleSessionId();
    [DllImport("kernel32")] static extern bool CloseHandle(IntPtr handle);
    [DllImport("wtsapi32")] static extern bool WTSQueryUserToken(int session,out IntPtr token);
    [DllImport("wtsapi32",CharSet=CharSet.Unicode)] static extern bool WTSQuerySessionInformation(IntPtr server,int session,int info,out IntPtr data,out int length);
    [DllImport("wtsapi32")] static extern void WTSFreeMemory(IntPtr data);
    [DllImport("wtsapi32")] static extern bool WTSDisconnectSession(IntPtr server,int session,bool wait);
    [DllImport("wtsapi32",CharSet=CharSet.Unicode)] static extern bool WTSSendMessage(IntPtr server,int session,string title,int titleBytes,string message,int bytes,int style,int timeout,out int result,bool wait);
    [DllImport("user32",SetLastError=true)] static extern bool ExitWindowsEx(uint flags,uint reason);

    static bool IsOwnerSession(int session,string sid) {
        IntPtr token;
        if(session<0 || !WTSQueryUserToken(session,out token)) return false;
        try { using(var identity=new WindowsIdentity(token)) return identity.User.Value==sid; }
        finally { CloseHandle(token); }
    }
    // First fields of WTSINFOEXW on x64: DWORD level, aligned union, session id, state, flags.
    static bool Unlocked(int session) {
        IntPtr data;int length;
        if(!WTSQuerySessionInformation(IntPtr.Zero,session,25,out data,out length))return false;
        try { return length>=20 && Marshal.ReadInt32(data)==1 && Marshal.ReadInt32(data,8)==session &&
            Marshal.ReadInt32(data,12)==0 && Marshal.ReadInt32(data,16)==1; }
        finally { WTSFreeMemory(data); }
    }

    void SetHeld(bool hold) {
        using(var user=new DirectoryEntry("WinNT://"+Environment.MachineName+"/"+Account+",user")) {
            var sid=new SecurityIdentifier((byte[])user.Properties["objectSID"].Value,0);
            if(sid.Value!=owner)throw new InvalidOperationException("Enrolled account identity changed");
            int flags=Convert.ToInt32(user.Properties["UserFlags"].Value);
            int requested=hold?flags|2:flags & ~2;
            if(requested!=flags){user.Properties["UserFlags"].Value=requested;user.CommitChanges();}
        }
    }
    void Save(RegistryKey key){key.SetValue("State",clock.Encode());key.Flush();}
    protected override void OnStart(string[] args) {
        using(var key=Registry.LocalMachine.OpenSubKey(Key)) {
            if(key==null || Convert.ToInt32(key.GetValue("Enabled",0))!=1)throw new InvalidOperationException("Strict mode is off");
            owner=(string)key.GetValue("Sid");
            clock=StrictClock.Load((int)key.GetValue("Minutes"),(string)key.GetValue("State",""));
        }
        timer=new Timer(Tick,null,0,1000);
    }
    protected override void OnStop(){lock(gate){if(timer!=null)timer.Dispose();timer=null;}}
    void Tick(object ignored) {
        lock(gate) {
            if(timer==null)return;
            try { using(var key=Registry.LocalMachine.OpenSubKey(Key,true)) {
                var today=DateTime.Now;
                string day=today.ToString("yyyy-MM-dd",System.Globalization.CultureInfo.InvariantCulture);
                if(String.CompareOrdinal(day,clock.Day)>0) {
                    if(clock.Held)SetHeld(false);
                    clock.Reset(today);Save(key);nextCharge=0;graceSession=-1;
                }
                int session=WTSGetActiveConsoleSessionId();
                bool target=IsOwnerSession(session,owner);
                long now=elapsed.ElapsedMilliseconds;
                if(!clock.Expired && target && Unlocked(session) && now>=nextCharge) {
                    nextCharge=now+5000;
                    clock.Reserve(5);
                    if(clock.WarningDue) {
                        int result;
                        string message="Осталось 5 минут. Сохраните документы: Conmi запросит выход из Windows.";
                        clock.Warned=WTSSendMessage(IntPtr.Zero,session,"Conmi",10,message,message.Length*2,0,30,out result,false);
                    }
                    Save(key);
                }
                if(!clock.Expired || (!clock.Held && nextCharge>now))return;
                // Persist ownership BEFORE changing account state, so boot/recovery can undo it.
                if(!clock.Held){clock.Held=true;Save(key);}
                SetHeld(true);
                if(!target){graceSession=-1;return;}
                if(graceSession!=session){graceSession=session;reachedAt=now;}
                if(now-reachedAt>=30000 && IsOwnerSession(session,owner))
                    WTSDisconnectSession(IntPtr.Zero,session,false);
            }}catch(Exception ex){Trace.TraceError(ex.Message);}
        }
    }

    // Runs with normal user permissions. A graceful logoff allows applications to veto.
    static void Agent() {
        using(var key=Registry.LocalMachine.OpenSubKey(Key)) {
            if(key==null || WindowsIdentity.GetCurrent().User.Value!=(string)key.GetValue("Sid"))return;
            bool requested=false;
            for(;;) {
                var state=StrictClock.Load((int)key.GetValue("Minutes"),(string)key.GetValue("State",""));
                if(!state.Held)requested=false;
                if(state.Held&&!requested){requested=true;ExitWindowsEx(0,0);}
                Thread.Sleep(1000);
            }
        }
    }
    static void Main(string[] args) {
        if(args.Length==1 && args[0]=="--agent"){try{Agent();}catch(Exception ex){Trace.TraceError(ex.Message);}return;}
        ServiceBase.Run(new Guard{ServiceName=ServiceId});
    }
 }
}
