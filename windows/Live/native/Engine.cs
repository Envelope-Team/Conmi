using System;
using System.IO;
using System.Linq;
using System.Collections.Generic;
using System.Xml;
using System.Xml.Serialization;
namespace Conmi.ScreenTime {
 public class AppInfo {public string Id="",Name="",Path="",Icon="",Source="";public bool Protected;}
 public class Usage {public string Day="",AppId="";public double Seconds;public int Activations;public long LastUtc;}
 public class Rule {public string AppId="";public bool Enabled=true;public int Minutes=0,WarnMinutes=5,Start=0,End=0,Days=127;public bool Schedule;public Rule Copy(){return (Rule)MemberwiseClone();}}
 public class AppGroup {public string Id="",Name="";public List<string> Members=new List<string>();}
 public class State {public DailyBudget Budget=new DailyBudget();public List<AppGroup> Groups=new List<AppGroup>();public int Version=12;public string Role="Solo",Language="ru",Zone=TimeZoneInfo.Local.Id;public bool Paired,ShareAggregate;public long LogicalUtc;public List<AppInfo> Apps=new List<AppInfo>();public List<Usage> Usage=new List<Usage>();public List<Rule> Rules=new List<Rule>();public List<Rule> Proposals=new List<Rule>();public List<string> Events=new List<string>();}
 public class Observation {public AppInfo App;public bool Active;public long IdleMilliseconds;}
 public sealed class Engine {
  public State State;public DateTime Utc;public bool ClockReview;public string Current="";Observation previous;double lastMono;bool seeded;
  public Engine(State s,DateTime wall){State=s;Utc=wall;if(s.LogicalUtc>0){var old=new DateTime(s.LogicalUtc,DateTimeKind.Utc);if(wall<old||wall-old>TimeSpan.FromMinutes(5)||Day(wall)!=Day(old)){Utc=old;ClockReview=true;}else Utc=wall;}State.LogicalUtc=Utc.Ticks;}
  public string Day(DateTime utc){return TimeZoneInfo.ConvertTimeFromUtc(DateTime.SpecifyKind(utc,DateTimeKind.Utc),TimeZoneInfo.FindSystemTimeZoneById(State.Zone)).ToString("yyyy-MM-dd");}
  public string Today {get{return Day(Utc);}}
  public string Yesterday {get{return TimeZoneInfo.ConvertTimeFromUtc(Utc,TimeZoneInfo.FindSystemTimeZoneById(State.Zone)).Date.AddDays(-1).ToString("yyyy-MM-dd");}}
  public void ResetSample(){previous=null;Current="";}
  public void ConfirmClock(DateTime wall){if(wall<Utc)throw new InvalidOperationException("Cannot move accounting clock backwards");Utc=wall;State.LogicalUtc=Utc.Ticks;ClockReview=false;ResetSample();seeded=false;}
  // Half-open intervals [last observation, current observation). A single monotonic cursor
  // is shared by foreground events and the safety poll: duplicate/stale events cannot replay time.
  public void Sample(double mono,DateTime wall,Observation now){
   if(Double.IsNaN(mono)||Double.IsInfinity(mono)||now==null)throw new ArgumentException("Invalid sample");
   if(seeded&&mono<=lastMono)return;
   if(!seeded){lastMono=mono;previous=now;seeded=true;Current=ActiveId(now);if(Current!="")Get(Today,Current).Activations++;return;}
   double dt=mono-lastMono;lastMono=mono;DateTime start=Utc;Utc=Utc.AddSeconds(dt);State.LogicalUtc=Utc.Ticks;
   if(Math.Abs((wall-Utc).TotalSeconds)>120)ClockReview=true;
   // Never infer activity over suspend, blocked dispatcher or unknown intervals.
   if(dt<=3&&previous!=null&&previous.Active&&previous.App!=null){
    double seconds=Math.Min(dt,Math.Max(0,60-previous.IdleMilliseconds/1000.0));
    if(seconds>0)Credit(previous.App.Id,start,start.AddSeconds(seconds));
   }
   string old=Current;Current=ActiveId(now);
   if(Current!=""&&Current!=old)Get(Today,Current).Activations++;
   previous=now;
  }
  static string ActiveId(Observation x){return x.Active&&x.IdleMilliseconds<60000&&x.App!=null?x.App.Id:"";}
  public string Target(string id){var g=State.Groups.FirstOrDefault(x=>x.Members.Contains(id));return g==null?id:g.Id;}
  public IEnumerable<string> Members(string id){var g=State.Groups.FirstOrDefault(x=>x.Id==id);return g==null?new[]{id}:g.Members.ToArray();}
  public AppGroup SetGroup(string id,string name,IEnumerable<string> members){
   if(State.Role=="Controller"||State.Paired)throw new InvalidOperationException("Edit groups as owner before pairing (or revoke delegation).");
   var ids=members.Distinct().ToList();name=(name??"").Trim();if(name.Length<1||name.Length>80||ids.Count<1)throw new InvalidOperationException("Name and at least one app required");
   if(ids.Any(x=>!State.Apps.Any(a=>a.Id==x&&!a.Protected&&!a.Id.StartsWith("group:"))))throw new InvalidOperationException("Unknown, nested or protected app");
   if(State.Groups.Any(g=>g.Id!=id&&g.Members.Intersect(ids).Any()))throw new InvalidOperationException("An app can belong to only one group");
   var group=State.Groups.FirstOrDefault(g=>g.Id==id);if(group==null){group=new AppGroup{Id="group:"+Guid.NewGuid().ToString("N")};State.Groups.Add(group);State.Apps.Add(new AppInfo{Id=group.Id,Source="Explicit app group"});}
   group.Name=name;group.Members=ids;State.Apps.First(x=>x.Id==group.Id).Name=name;
   // Membership changes alter a quota's scope. Reset policies only after UI owner confirmation;
   // raw usage never moves or duplicates; the new quota includes members' full day history.
   State.Rules.RemoveAll(r=>r.AppId==group.Id||ids.Contains(r.AppId));State.Proposals.Clear();Log("Group membership saved; choose new quota");return group;
  }
  public void RemoveGroup(string id){if(State.Role=="Controller"||State.Paired)throw new InvalidOperationException("Owner only; revoke pairing first");State.Groups.RemoveAll(g=>g.Id==id);State.Apps.RemoveAll(a=>a.Id==id&&a.Id.StartsWith("group:"));State.Rules.RemoveAll(r=>r.AppId==id);State.Proposals.Clear();Log("Group removed; raw history retained");}
  public Usage Get(string day,string id){var x=State.Usage.FirstOrDefault(v=>v.Day==day&&v.AppId==id);if(x==null){x=new Usage{Day=day,AppId=id};State.Usage.Add(x);}return x;}
  void Credit(string id,DateTime from,DateTime to){ // Poll <=3 seconds: split at UTC second boundaries, including local midnight/DST.
   while(from<to){var next=from.AddTicks(TimeSpan.TicksPerSecond-from.Ticks%TimeSpan.TicksPerSecond);if(next>to)next=to;var u=Get(Day(from),id);u.Seconds+=(next-from).TotalSeconds;u.LastUtc=next.Ticks;from=next;}
  }
  public double Used(string id,string day){return State.Usage.Where(x=>Members(id).Contains(x.AppId)&&x.Day==day).Sum(x=>x.Seconds);}
  public Rule RuleFor(string id){return State.Rules.FirstOrDefault(x=>x.AppId==Target(id));}
  public string LimitStatus(string id){var r=RuleFor(id);if(r==null||!r.Enabled)return "None";var local=TimeZoneInfo.ConvertTimeFromUtc(Utc,TimeZoneInfo.FindSystemTimeZoneById(State.Zone));int minute=local.Hour*60+local.Minute;int day=(int)local.DayOfWeek;bool chosen=(r.Days&(1<<day))!=0;
   if(r.Schedule){bool allowed;if(r.Start==r.End)allowed=chosen;else if(r.Start<r.End)allowed=chosen&&minute>=r.Start&&minute<r.End;else allowed=(chosen&&minute>=r.Start)||((r.Days&(1<<((day+6)%7)))!=0&&minute<r.End);if(!allowed)return "Schedule";}
   else if(!chosen)return "None";
   double left=r.Minutes*60-Used(r.AppId,Today);if(r.Minutes>0&&left<=0)return "Reached";if(r.Minutes>0&&left<=r.WarnMinutes*60)return "Warning";return "Available";
  }
  public void PutRule(Rule r,bool proposal){r=r.Copy();r.AppId=Target(r.AppId);if(r.Minutes<0||r.Minutes>1440||r.WarnMinutes<0||r.WarnMinutes>60||r.Start<0||r.Start>=1440||r.End<0||r.End>=1440||r.Days<1||r.Days>127)throw new InvalidOperationException("Invalid rule");var a=State.Apps.FirstOrDefault(x=>x.Id==r.AppId);if(a==null||a.Protected)throw new InvalidOperationException("Protected or unknown app");if(proposal){if(State.Role!="Controller"||!State.Paired)throw new InvalidOperationException("Participant consent required");State.Proposals.RemoveAll(x=>x.AppId==r.AppId);State.Proposals.Add(r.Copy());Log("Proposal: "+a.Name);}else{if(State.Role!="Solo")throw new InvalidOperationException("Use proposal consent");Apply(r);}}
  void Apply(Rule r){State.Rules.RemoveAll(x=>x.AppId==r.AppId);State.Rules.Add(r.Copy());Log("Rule saved");}
  public void Decide(bool accept){if(State.Role!="Participant"||!State.Paired)throw new InvalidOperationException("Participant consent required");if(accept)foreach(var r in State.Proposals.ToArray()){var a=State.Apps.FirstOrDefault(x=>x.Id==r.AppId);if(a!=null&&!a.Protected)Apply(r);}State.Proposals.Clear();Log(accept?"Proposals accepted":"Proposals declined");}
  public void Revoke(){if(State.Role!="Participant")throw new InvalidOperationException("Participant only");State.Paired=false;State.ShareAggregate=false;State.Proposals.Clear();State.Rules.Clear();Log("Delegation revoked");}
  public void Log(string text){State.Events.Insert(0,Utc.ToString("o")+" "+text);if(State.Events.Count>100)State.Events.RemoveRange(100,State.Events.Count-100);}
 }
 public sealed class Store:IDisposable {
  public readonly string Folder,FileName;FileStream lease;
  public Store(string folder){Folder=folder;Directory.CreateDirectory(folder);FileName=Path.Combine(folder,"screen-time.xml");lease=new FileStream(Path.Combine(folder,"writer.lock"),FileMode.OpenOrCreate,FileAccess.ReadWrite,FileShare.None);}
  public State Load(){if(!File.Exists(FileName))return new State();var state=Read(FileName);string migration=FileName+".pre12";if(!File.Exists(migration))File.Copy(FileName,migration,false);return state;}
  public static State Read(string file){if(new FileInfo(file).Length>32*1024*1024)throw new IOException("State too large");using(var f=File.OpenRead(file))using(var r=XmlReader.Create(f,new XmlReaderSettings{DtdProcessing=DtdProcessing.Prohibit,XmlResolver=null})){var s=(State)new XmlSerializer(typeof(State)).Deserialize(r);if((s.Version!=11&&s.Version!=12)||s.Apps==null||s.Usage==null||s.Rules==null||s.Proposals==null||s.Events==null||!new[]{"Solo","Participant","Controller"}.Contains(s.Role)||s.Usage.Any(x=>double.IsNaN(x.Seconds)||double.IsInfinity(x.Seconds)||x.Seconds<0)||s.Usage.GroupBy(x=>x.Day+"|"+x.AppId).Any(x=>x.Count()>1)||s.Apps.Any(x=>x==null||String.IsNullOrEmpty(x.Id)||x.Name==null)||s.Rules.Concat(s.Proposals).Any(x=>x==null||x.Minutes<0||x.Minutes>1440||x.WarnMinutes<0||x.WarnMinutes>60||x.Start<0||x.Start>=1440||x.End<0||x.End>=1440||x.Days<1||x.Days>127)||s.LogicalUtc<0||s.LogicalUtc>DateTime.MaxValue.Ticks)throw new IOException("Invalid state; original preserved");TimeZoneInfo.FindSystemTimeZoneById(s.Zone);
   if(s.Groups==null||s.Groups.Any(g=>g==null||g.Members==null||String.IsNullOrWhiteSpace(g.Name)||!g.Id.StartsWith("group:")||g.Members.Count==0||g.Members.Distinct().Count()!=g.Members.Count||g.Members.Any(id=>!s.Apps.Any(a=>a.Id==id&&!a.Protected&&!a.Id.StartsWith("group:"))))||s.Groups.SelectMany(g=>g.Members).GroupBy(x=>x).Any(g=>g.Count()>1)||s.Groups.GroupBy(g=>g.Id).Any(g=>g.Count()>1)||s.Groups.Any(g=>!s.Apps.Any(a=>a.Id==g.Id)))throw new IOException("Invalid groups; original preserved");
   s.Version=12;return s;}}
  public void Save(State s){string temp=FileName+".tmp";using(var f=new FileStream(temp,FileMode.Create,FileAccess.Write,FileShare.None)){new XmlSerializer(typeof(State)).Serialize(f,s);f.Flush(true);}if(File.Exists(FileName))File.Replace(temp,FileName,FileName+".bak");else File.Move(temp,FileName);}
  public void DeleteHistory(State s){s.Usage.Clear();s.Events.Clear();Save(s);if(File.Exists(FileName+".bak"))File.Delete(FileName+".bak");if(File.Exists(FileName+".pre12"))File.Delete(FileName+".pre12");}
  public void Dispose(){if(lease!=null)lease.Dispose();}
 }
}
