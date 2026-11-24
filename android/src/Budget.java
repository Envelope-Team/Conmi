package com.example.kletb;
import android.app.*;
import android.app.usage.*;
import android.content.Context;
import android.os.Process;
import java.util.*;
import org.json.*;

final class Budget {
    static Set<String> ids(JSONObject rule){
        Set<String> ids=new HashSet<>();JSONArray apps=rule.optJSONArray("apps");
        if(apps!=null)for(int i=0;i<apps.length();i++)ids.add(apps.optJSONObject(i).optString("id"));
        return ids;
    }
    static boolean allowed(Context c){
        AppOpsManager ops=(AppOpsManager)c.getSystemService(Context.APP_OPS_SERVICE);
        return ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS,Process.myUid(),c.getPackageName())==AppOpsManager.MODE_ALLOWED;
    }
    // Retain the settled prefix; replay a short tail for late Android events.
    private static final Map<Long,UsageClock> prefixes=new LinkedHashMap<>();
    private static long previousWall,previousElapsed;
    static synchronized UsageClock read(Context c,long since){
        if(!allowed(c)){prefixes.clear();return null;}
        Calendar day=Calendar.getInstance();day.set(Calendar.HOUR_OF_DAY,0);day.set(Calendar.MINUTE,0);day.set(Calendar.SECOND,0);day.set(Calendar.MILLISECOND,0);
        long now=System.currentTimeMillis(),elapsed=android.os.SystemClock.elapsedRealtime();
        if(Math.abs((now-previousWall)-(elapsed-previousElapsed))>2000 || now<previousWall)prefixes.clear();
        previousWall=now;previousElapsed=elapsed;
        long start=Math.max(day.getTimeInMillis(),since),cut=Math.max(start,now-30000);
        UsageClock prefix=prefixes.get(start);
        long begin=prefix==null?start-86400000L:prefix.last;
        UsageEvents events=((UsageStatsManager)c.getSystemService(Context.USAGE_STATS_SERVICE)).queryEvents(begin,now);
        if(events==null)return null;
        if(prefix==null)prefix=new UsageClock(start);
        UsageClock live=null;
        UsageEvents.Event e=new UsageEvents.Event();
        while(events.hasNextEvent()){
            events.getNextEvent(e);
            if(e.getTimeStamp()>=cut && live==null){prefix.advance(cut);live=new UsageClock(prefix);}
            (live==null?prefix:live).event(e.getTimeStamp(),e.getEventType(),e.getPackageName());
        }
        prefix.advance(cut);
        if(!prefixes.containsKey(start)&&prefixes.size()>=3)prefixes.remove(prefixes.keySet().iterator().next());
        prefixes.put(start,prefix);
        if(live==null)live=new UsageClock(prefix);
        live.advance(now);return live;
    }
    static int minutes(JSONObject rule){
        JSONObject extra=rule.optJSONObject("extra");
        boolean active=extra!=null && extra.optLong("end")>System.currentTimeMillis() &&
            ("approved".equals(extra.optString("state"))||"applied".equals(extra.optString("state")));
        return rule.optInt("minutes")+(active?15:0);
    }
    static long used(Context c,JSONObject r){
        UsageClock clock=read(c,r.optLong("since"));if(clock==null)return -1;
        long sum=0;for(String id:ids(r))sum+=clock.app(id);return sum;
    }
}
