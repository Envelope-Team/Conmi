using System;
using System.IO;
using System.Linq;
namespace Conmi.ScreenTime {
 internal static class Checks {
  static int count;static void Check(string name,bool ok){if(!ok)throw new Exception("FAIL: "+name);Console.WriteLine("PASS: "+name);count++;}
  static Observation O(AppInfo a,bool active,long idle){return new Observation{App=a,Active=active,IdleMilliseconds=idle};}
  static int Main(){try{var date=new DateTime(2026,1,2,20,0,0);
   var budget=new DailyBudget();budget.SetMinutes(480);budget.Advance(date,0,false);
   budget.UsedSeconds=28799;budget.Advance(date,1,false);Check("Locked session excluded from PC budget",!budget.Reached);
   budget.Advance(date,100,true);Check("Suspend gap excluded from PC budget",!budget.Reached);
   budget.Advance(date,1,true);Check("Eight hours triggers break",budget.Reached);
   budget.ReleasedDay=budget.Day;Check("Offline release until tomorrow",!budget.Reached);
   budget.Advance(date.Date.AddDays(1),1,true);Check("Midnight resets computer budget",budget.UsedSeconds==0&&!budget.Reached);
   DateTime now=new DateTime(2026,1,1,12,0,0,DateTimeKind.Utc);var a=new AppInfo{Id="test:a",Name="App A"};var b=new AppInfo{Id="test:b",Name="App B"};var s=new State{Zone="UTC"};s.Apps.Add(a);s.Apps.Add(b);var e=new Engine(s,now);e.Sample(0,now,O(a,true,0));e.Sample(1,now.AddSeconds(1),O(a,true,0));Check("Foreground one second",e.Used(a.Id,e.Today)==1);
   e.Sample(1.25,now.AddSeconds(1.25),O(b,true,0));Check("Switch closes previous interval",e.Used(a.Id,e.Today)==1.25);
   e.Sample(1.5,now.AddSeconds(1.5),O(a,true,0));Check("Subsecond app visit recorded",e.Used(b.Id,e.Today)==0.25);
   double total=s.Usage.Sum(x=>x.Seconds);e.Sample(1.5,now,O(b,true,0));e.Sample(1.4,now,O(b,true,0));Check("Duplicate and stale events ignored",s.Usage.Sum(x=>x.Seconds)==total&&e.Current==a.Id);
   e.Sample(2,now.AddSeconds(2),O(a,true,59500));e.Sample(3,now.AddSeconds(3),O(a,true,60500));Check("Idle boundary clipped at 60 seconds",e.Used(a.Id,e.Today)==2.25);
   e.Sample(4,now.AddSeconds(4),O(a,true,61500));Check("Idle interval excluded",e.Used(a.Id,e.Today)==2.25);
   e.Sample(5,now.AddSeconds(5),O(a,true,0));e.Sample(6,now.AddSeconds(6),O(a,false,0));Check("Lock event closes prior interval",e.Used(a.Id,e.Today)==3.25);
   e.Sample(7,now.AddSeconds(7),O(a,false,0));Check("Locked interval excluded",e.Used(a.Id,e.Today)==3.25);
   e.Sample(100,now.AddSeconds(100),O(b,true,0));Check("Suspend gap excluded",e.Used(b.Id,e.Today)==0.25);
   e.Sample(101,now.AddDays(2),O(b,true,0));Check("Clock jump does not reset quota",e.Today=="2026-01-01"&&e.ClockReview&&e.Used(b.Id,e.Today)==1.25);
   Check("Observed activations",e.Get(e.Today,a.Id).Activations==3);
   var midnight=new Engine(new State{Zone="UTC"},new DateTime(2026,1,1,23,59,59,DateTimeKind.Utc));midnight.Sample(0,midnight.Utc,O(a,true,0));midnight.Sample(2,midnight.Utc.AddSeconds(2),O(a,true,0));Check("Midnight intervals split",midnight.Used(a.Id,"2026-01-01")==1&&midnight.Used(a.Id,"2026-01-02")==1);
   var resumed=new Engine(s,now.AddDays(1));Check("Restart across date requires review",resumed.ClockReview&&resumed.Today==e.Today);bool back=false;try{resumed.ConfirmClock(now.AddDays(-1));}catch{back=true;}Check("Backward reconciliation refused",back);
   e.PutRule(new Rule{AppId=a.Id,Minutes=1,WarnMinutes=1},false);Check("Warning based on used quota",e.LimitStatus(a.Id)=="Warning");e.Get(e.Today,a.Id).Seconds=61;Check("Limit reached",e.LimitStatus(a.Id)=="Reached");e.PutRule(new Rule{AppId=a.Id,Enabled=false,Minutes=1},false);Check("Own rule disabled",e.LimitStatus(a.Id)=="None");a.Protected=true;bool blocked=false;try{e.PutRule(new Rule{AppId=a.Id},false);}catch{blocked=true;}Check("Protected apps reject rules",blocked);a.Protected=false;
   s.Role="Controller";s.Paired=true;e.PutRule(new Rule{AppId=a.Id,Minutes=2},true);Check("Proposal does not apply immediately",s.Proposals.Count==1&&!e.RuleFor(a.Id).Enabled);s.Role="Participant";e.Decide(true);Check("Participant consent applies proposal",e.RuleFor(a.Id).Minutes==2);e.Revoke();Check("Revocation removes authority",!s.Paired&&s.Rules.Count==0);
   var overnight=new State{Zone="UTC"};overnight.Apps.Add(a);var oe=new Engine(overnight,new DateTime(2026,1,5,23,0,0,DateTimeKind.Utc));oe.PutRule(new Rule{AppId=a.Id,Schedule=true,Start=22*60,End=7*60,Days=2},false);Check("Monday overnight starts Monday",oe.LimitStatus(a.Id)=="Available");oe.ConfirmClock(new DateTime(2026,1,6,6,0,0,DateTimeKind.Utc));Check("Overnight extends to Tuesday",oe.LimitStatus(a.Id)=="Available");oe.ConfirmClock(new DateTime(2026,1,6,8,0,0,DateTimeKind.Utc));Check("Outside availability identified",oe.LimitStatus(a.Id)=="Schedule");
   var gs=new State{Zone="UTC"};gs.Apps.Add(a);gs.Apps.Add(b);var ge=new Engine(gs,now);ge.Get(ge.Today,a.Id).Seconds=600;ge.Get(ge.Today,b.Id).Seconds=1200;var group=ge.SetGroup("","Discord",new[]{a.Id,b.Id});ge.PutRule(new Rule{AppId=group.Id,Minutes=30},false);
   Check("Group quota includes earlier usage",ge.Used(group.Id,ge.Today)==1800&&ge.LimitStatus(a.Id)=="Reached"&&ge.LimitStatus(b.Id)=="Reached");
   Check("Group aggregates do not double total",gs.Usage.Sum(x=>x.Seconds)==1800&&gs.Usage.All(x=>x.AppId!=group.Id));
   bool overlap=false;try{ge.SetGroup("","Other",new[]{a.Id});}catch{overlap=true;}Check("Overlapping groups rejected",overlap);
   gs.Role="Controller";bool noOwner=false;try{ge.SetGroup(group.Id,"Changed",new[]{a.Id});}catch{noOwner=true;}Check("Controller cannot silently change group scope",noOwner);gs.Role="Solo";
   ge.ConfirmClock(now.AddDays(1));Check("Next-day group quota starts empty",ge.Used(group.Id,ge.Today)==0&&ge.LimitStatus(a.Id)=="Available");
   var repeated=new Engine(new State{Zone="UTC"},now);for(int i=0;i<10;i++){double t=i*4;repeated.Sample(t,now.AddSeconds(t),O(a,true,0));repeated.Sample(t+1,now.AddSeconds(t+1),O(a,false,0));repeated.Sample(t+2,now.AddSeconds(t+2),O(a,false,0));}Check("Ten visits accumulate ten seconds",repeated.Used(a.Id,repeated.Today)==10);
   string groupDir=Path.Combine(Path.GetTempPath(),"ConmiGroupChecks-"+Guid.NewGuid().ToString("N"));using(var st=new Store(groupDir)){st.Save(gs);var loaded=st.Load();Check("Groups persist",loaded.Groups.Count==1&&loaded.Groups[0].Members.Count==2);Check("Reload does not duplicate group usage",new Engine(loaded,ge.Utc).Used(group.Id,"2026-01-01")==1800);}
   ge.RemoveGroup(group.Id);Check("Ungroup preserves raw history",gs.Groups.Count==0&&gs.Usage.Sum(x=>x.Seconds)==1800);
   string dir=Path.Combine(Path.GetTempPath(),"ConmiChecks-"+Guid.NewGuid().ToString("N"));using(var store=new Store(dir)){store.Save(s);var copy=store.Load();Check("Atomic persistence restores usage",copy.Usage.Sum(x=>x.Seconds)==s.Usage.Sum(x=>x.Seconds));store.Save(s);Check("Snapshot save cannot duplicate intervals",store.Load().Usage.Sum(x=>x.Seconds)==s.Usage.Sum(x=>x.Seconds));bool locked=false;try{using(var other=new Store(dir)){} }catch(IOException){locked=true;}Check("Single writer across sessions",locked);store.DeleteHistory(s);Check("History and backup deletion",store.Load().Usage.Count==0&&!File.Exists(store.FileName+".bak"));File.WriteAllText(store.FileName,"broken");bool invalid=false;try{store.Load();}catch{invalid=true;}Check("Damaged state preserved, not reset",invalid&&File.ReadAllText(store.FileName)=="broken");} // Keep only the randomly generated test folder for inspection; no user paths removed.
   string migrationDir=Path.Combine(Path.GetTempPath(),"ConmiMigrationChecks-"+Guid.NewGuid().ToString("N"));using(var st=new Store(migrationDir)){var oldState=new State{Version=11,Zone="UTC"};oldState.Apps.Add(a);oldState.Usage.Add(new Usage{Day="2026-01-01",AppId=a.Id,Seconds=37});st.Save(oldState);string original=File.ReadAllText(st.FileName);var upgraded=st.Load();st.Save(upgraded);Check("Version 11 migration preserves seconds",upgraded.Version==12&&upgraded.Usage[0].Seconds==37);Check("Pre-upgrade copy retained byte for byte",File.ReadAllText(st.FileName+".pre12")==original);st.DeleteHistory(upgraded);Check("Delete history also deletes migration copy",!File.Exists(st.FileName+".pre12"));}
   Check("Same exe canonical ID",WindowsMonitor.Identity(@"C:\Apps\A.exe","")==WindowsMonitor.Identity(@"c:\apps\a.exe",""));Check("AUMID identity stable",WindowsMonitor.Identity(@"C:\v1\x.exe","Package!App")==WindowsMonitor.Identity(@"C:\v2\x.exe","Package!App"));Check("Rescue protected",WindowsMonitor.IsProtected(@"C:\Tools\Conmi.ScreenTime.Rescue.exe"));Console.WriteLine(count+" checks PASS. No native discovery, foreground polling, or system policy test was executed.");return 0;}catch(Exception ex){Console.Error.WriteLine(ex);return 1;}}
 }
}
