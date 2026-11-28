package com.example.kletb;

import android.accessibilityservice.AccessibilityService;
import android.app.KeyguardManager;
import android.os.*;
import android.view.accessibility.AccessibilityEvent;
import android.widget.Toast;
import android.content.SharedPreferences;
import org.json.*;
import java.util.concurrent.*;

public class LimitNotice extends AccessibilityService {
    private String front="";
    private final Handler main=new Handler(Looper.getMainLooper());
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private boolean busy,closed;
    private final Runnable check=this::inspect;
    private void inspect(){
        if(closed||busy||front.isEmpty())return;
        final String pkg=front;busy=true;
        worker.execute(()->{
            String message=null;
            try{
                if(Catalog.eligible(this,pkg)){
                    String reason=reason(pkg);
                    if(reason!=null){
                        String name=getPackageManager().getApplicationLabel(getPackageManager().getApplicationInfo(pkg,0)).toString();
                        message=name+" · "+reason;
                    }
                }
            }catch(Exception e){android.util.Log.w("Conmi","Проверка лимита",e);}
            final String notice=message;
            main.post(()->{
                busy=false;if(closed)return;
                if(pkg.equals(front)&&notice!=null && ((PowerManager)getSystemService(POWER_SERVICE)).isInteractive()
                    && !((KeyguardManager)getSystemService(KEYGUARD_SERVICE)).isKeyguardLocked()){
                    if(performGlobalAction(GLOBAL_ACTION_HOME)){
                        // Ограничение сработало, значит точное время сейчас важно. Если с
                        // перезагрузки сверки с сервером не было, TrustedClock даёт нижнюю
                        // оценку. Запускаем фоновую сверку, частоту ограничивает TrustedClock.
                        TrustedClock.syncAsync(this);
                        getSharedPreferences("lastLimit",0).edit().putBoolean("group",notice.contains(Strings.get(this,"Общий лимит группы"))).putString("text",notice).putLong("at",TrustedClock.now(this)).apply();
                        Toast.makeText(this,notice,Toast.LENGTH_LONG).show();
                    }
                }
                main.removeCallbacks(check);main.postDelayed(check,pkg.equals(front)?5000:100);
            });
        });
    }
    private String usageLine(String key,long used,int minutes){
        return Strings.get(this,key)+" · "+used/60000+" / "+minutes+" "+Strings.get(this,"мин");
    }
    private String reason(String pkg)throws JSONException{
        JSONObject r=new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
        // Все сроки правил сверяем с доверенным временем, а не с системными часами:
        // перевод часов вперёд больше не завершает задание досрочно.
        final long now=TrustedClock.now(this);
        if("block".equals(r.optString("kind"))&&"accepted".equals(r.optString("state"))&&r.optLong("until")>now&&Budget.ids(r).contains(pkg)){
            String end=android.text.format.DateFormat.getTimeFormat(this).format(new java.util.Date(r.optLong("until")));
            return String.format(Strings.get(this,"Блокировка до %s"),end);
        }
        if(AppPrefs.isNightNow(this))return String.format(Strings.get(this,"Время сна до %s"),String.format(java.util.Locale.ROOT,"%02d:00",AppPrefs.getNightTo(this)));
        UsageClock today=Budget.read(this,0);if(today==null)return null;
        JSONObject device=RuleSet.find(r,"device");
        if("device".equals(device.optString("kind"))&&"accepted".equals(r.optString("state"))&&r.optLong("until")>now&&today.total>=device.optInt("minutes")*60000L)return Strings.get(this,"Дневной лимит достигнут")+" · "+Strings.get(this,"До полуночи или окончания задания");
        SharedPreferences prefs=getSharedPreferences("parental",0);
        if(prefs.getBoolean("dailyOn",true) && today.total>=AppPrefs.getLimitMin(this)*60000L)return usageLine("Дневной лимит",today.total,AppPrefs.getLimitMin(this))+" · 00:00";
        int minutes=new JSONObject(prefs.getString("perApp","{}")).optInt(pkg);
        if(minutes>0 && today.app(pkg)>=minutes*60000L)return usageLine("Личный лимит",today.app(pkg),minutes)+" · 00:00";

        for(JSONObject item:RuleSet.items(r))if("apps".equals(item.optString("kind")) && "accepted".equals(item.optString("state")) && item.optLong("until")>now && Budget.ids(item).contains(pkg)
            ){
            long used=Budget.used(this,item);
            if(used>=Budget.minutes(this,item)*60000L)return usageLine("Общий лимит группы",used,Budget.minutes(this,item))+" · "+Strings.get(this,"До полуночи или окончания задания");
        }
        return null;
    }
    public void onAccessibilityEvent(AccessibilityEvent event){
        if(event.getPackageName()==null)return;
        String next=event.getPackageName().toString();if(next.equals(front))return;
        front=next;main.removeCallbacks(check);main.postDelayed(check,150);
    }
    public void onInterrupt(){front="";main.removeCallbacks(check);}
    public void onDestroy(){closed=true;main.removeCallbacks(check);worker.shutdownNow();super.onDestroy();}
}
