package com.example.kletb;

import java.util.HashMap;
// Integrate the visible foreground intervals, clipped to the local day or rule start.
final class UsageClock {
    final HashMap<String,Long> apps=new HashMap<>();
    long total=0, last;
    boolean interactive=true, unlocked=true;
    String front="";
    UsageClock(long start){last=start;}
    UsageClock(UsageClock other){
        last=other.last;total=other.total;interactive=other.interactive;
        unlocked=other.unlocked;front=other.front;apps.putAll(other.apps);
    }
    void advance(long timestamp){
        long t=Math.max(last,timestamp),delta=t-last;
        if(delta>0 && interactive && unlocked && !front.isEmpty()){
            total+=delta;
            Long prior=apps.get(front);apps.put(front,(prior==null?0L:prior)+delta);
        }
        last=t;
    }
    void event(long time,int type,String pkg){
        advance(time);
        switch(type){
            case 1:front=pkg==null?"":pkg;break;
            case 2:if(front.equals(pkg))front="";break;
            case 15:interactive=true;break;
            case 16:interactive=false;break;
            case 17:unlocked=false;break;
            case 18:unlocked=true;break;
            case 26:case 27:front="";break;
        }
    }
    long app(String id){Long value=apps.get(id);return value==null?0L:value;}
}
