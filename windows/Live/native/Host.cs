using System;using System.IO;using System.Linq;using System.Threading;using System.Diagnostics;using System.Web.Script.Serialization;using System.Collections.Generic;
namespace Conmi.ScreenTime {
class Command {public string op,id,name;public int minutes,start,end,days;public bool skipIdle,enabled,schedule;public string[] members;}
class Host {
 static object gate=new object();static JavaScriptSerializer json=new JavaScriptSerializer{MaxJsonLength=16000000};static Engine engine;static Store store;static bool enabled=false;static string error="";static Stopwatch clock=Stopwatch.StartNew();static int ticks;
 static void Emit(object x){Console.WriteLine(new JavaScriptSerializer{MaxJsonLength=16000000}.Serialize(x));Console.Out.Flush();}
 static void Snapshot(){var s=engine.State;Emit(new {type="snapshot",enabled=enabled,error=error,clockReview=engine.ClockReview,today=engine.Today,strict=StrictStatus.Read(),budget=s.Budget,current=engine.Current,total=s.Usage.Where(x=>x.Day==engine.Today).Sum(x=>x.Seconds),apps=s.Apps.Where(a=>!a.Id.StartsWith("group:")).Select(a=>new{id=a.Id,name=a.Name,protect=a.Protected,used=engine.Used(a.Id,engine.Today),target=engine.Target(a.Id),status=engine.LimitStatus(a.Id),rule=engine.RuleFor(a.Id)}).ToArray(),groups=s.Groups,history=s.Usage.GroupBy(x=>x.Day).OrderByDescending(x=>x.Key).Take(30).Select(g=>new{day=g.Key,seconds=g.Sum(x=>x.Seconds)}).ToArray()});}
 static bool pollingSupport;
 static void PollSupport() {
    var budget=engine.State.Budget;
    string ack=budget.PendingSupportAck;
    string current=(budget.Reached || budget.Frozen) ? budget.SupportCase : "";
    if(pollingSupport || (String.IsNullOrEmpty(ack) && String.IsNullOrEmpty(current)))return;
    pollingSupport=true;
    ThreadPool.QueueUserWorkItem(delegate {
       try {
          if(!String.IsNullOrEmpty(ack)){
             var old=SupportCase.Load(store.Folder,ack);
             if(old!=null)old.Acknowledge();
             lock(gate){if(budget.PendingSupportAck==ack){budget.PendingSupportAck="";store.Save(engine.State);}}
          }
          if(String.IsNullOrEmpty(current))return;
          var ticket=SupportCase.Load(store.Folder,current);
          if(ticket==null || !ticket.Approved())return;
          lock(gate){
             if(!(budget.Reached || budget.Frozen) || budget.SupportCase!=current || StrictStatus.Read()!=null)return;
             EndPeriod();
             budget.PendingSupportAck=current;
             store.Save(engine.State);
          }
       }catch(Exception ex){Console.Error.WriteLine("Support: "+ex.Message);}
       finally{lock(gate){pollingSupport=false;}}
    });
 }
 static void EndPeriod() {
    var budget=engine.State.Budget;
    if(budget.PeriodEnd!=0)foreach(var rule in engine.State.Rules)rule.Enabled=false;
    budget.PeriodEnd=0;
    budget.SetMinutes(0);
    budget.SupportCase="";
 }
 static double previousTick;
 static bool previousUnlocked;
 static void UpdateBudget() {
    var budget = engine.State.Budget;
    if(budget.PeriodEnd!=0 && !budget.Frozen){EndPeriod();store.Save(engine.State);}
    double now = clock.Elapsed.TotalSeconds;
    bool before = budget.Reached;
    budget.Advance(DateTime.Now, now-previousTick, previousUnlocked);
    previousTick=now;
    previousUnlocked=budget.Minutes>0 && WindowsMonitor.InteractiveDesktop() && (!budget.SkipIdle || WindowsMonitor.RecentlyUsed() || Playback.ActiveOrUnavailable());
    bool needsCase = budget.Reached && String.IsNullOrEmpty(budget.SupportCase);
    if(needsCase) budget.SupportCase = "C-" + Guid.NewGuid().ToString("N").ToUpperInvariant();
    if(before!=budget.Reached || needsCase)store.Save(engine.State);
    if(budget.Reached) BreakScreen.Show(
        delegate { lock(gate) return budget.Reached; },
        delegate { lock(gate) { budget.ReleasedDay=budget.Day; store.Save(engine.State); } },store.Folder,budget.SupportCase,budget.PeriodEnd);
 }
 static void Tick(object unused){lock(gate){try{UpdateBudget();if(ticks%30==0)PollSupport();var o=enabled?WindowsMonitor.Read(true,true):new Observation{Active=false};if(enabled)Discovery.Merge(engine.State,o.App);engine.Sample(clock.Elapsed.TotalSeconds,DateTime.UtcNow,o);if(++ticks%20==0)store.Save(engine.State);if(ticks%2==0)Snapshot();}catch(Exception ex){enabled=false;engine.ResetSample();error=ex.Message;Snapshot();}}}
 static int Main(){Console.InputEncoding=new System.Text.UTF8Encoding(false);Console.OutputEncoding=new System.Text.UTF8Encoding(false);try{using(store=new Store(Environment.GetEnvironmentVariable("CONMI_DATA_DIR")??Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Conmi","Live14"))){engine=new Engine(store.Load(),DateTime.UtcNow);using(var timer=new Timer(Tick,null,0,500)){string line;while((line=Console.ReadLine())!=null){string request="";try{if(line.Length>65536)throw new Exception("Request too large");var envelope=json.Deserialize<Dictionary<string,object>>(line);request=Convert.ToString(envelope["request"]);var c=json.Deserialize<Command>(line);if(c.op=="discover"){var result=Discovery.Run();lock(gate){foreach(var a in result.Apps)Discovery.Merge(engine.State,a);error=String.Join("; ",result.Warnings??new List<string>());store.Save(engine.State);Emit(new{type="reply",request=request,ok=true});Snapshot();}continue;}
 lock(gate){if(engine.State.Budget.Frozen && new[]{"budget","rule","group","ungroup","pause"}.Contains(c.op))throw new InvalidOperationException("Настройки закрыты до окончания срока.");
 switch(c.op){case "budget":if(StrictStatus.Read()!=null)throw new InvalidOperationException("Лимит задаёт владелец строгого профиля.");if(c.days<0 || c.days>30)throw new ArgumentOutOfRangeException("days");engine.State.Budget.SetMinutes(c.minutes);if(c.minutes>0)engine.State.Budget.StartPeriod(c.days==0?1:c.days);engine.State.Budget.SkipIdle=c.skipIdle;break;case "start":enabled=true;engine.ResetSample();break;case "pause":enabled=false;engine.ResetSample();break;case "clock":engine.ConfirmClock(DateTime.UtcNow);break;case "rule":engine.PutRule(new Rule{AppId=c.id,Minutes=c.minutes,Enabled=c.enabled,Schedule=c.schedule,Start=c.start,End=c.end},false);break;case "group":engine.SetGroup(c.id,c.name,c.members??new string[0]);break;case "ungroup":engine.RemoveGroup(c.id);break;case "quit":store.Save(engine.State);Emit(new{type="reply",request=request,ok=true});return 0;default:throw new Exception("Unknown command");}error="";store.Save(engine.State);Emit(new{type="reply",request=request,ok=true});Snapshot();}}
 catch(Exception ex){lock(gate){Emit(new{type="reply",request=request,ok=false,error=ex.Message});}}}store.Save(engine.State);}}return 0;}catch(Exception e){Console.Error.WriteLine(e.Message);return 1;}}
}}
