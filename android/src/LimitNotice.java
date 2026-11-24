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
                        getSharedPreferences("lastLimit",0).edit().putBoolean("group",notice.contains("общий лимит группы")).putString("text",notice).putLong("at",TrustedClock.now(this)).apply();
                        Toast.makeText(this,notice,Toast.LENGTH_LONG).show();
                    }
                }
                main.removeCallbacks(check);main.postDelayed(check,pkg.equals(front)?5000:100);
            });
        });
    }
    private String reason(String pkg)throws JSONException{
        JSONObject r=new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
        // Все сроки правил сверяем с доверенным временем, а не с системными часами:
        // перевод часов вперёд больше не завершает задание досрочно.
        final long now=TrustedClock.now(this);
        if("block".equals(r.optString("kind"))&&"accepted".equals(r.optString("state"))&&r.optLong("until")>now&&Budget.ids(r).contains(pkg)){
            String end=android.text.format.DateFormat.getTimeFormat(this).format(new java.util.Date(r.optLong("until")));
            return "совместная блокировка до "+end;
        }
        if(AppPrefs.isNightNow(this))return String.format(java.util.Locale.ROOT,"ночное расписание до %02d:00",AppPrefs.getNightTo(this));
        UsageClock today=Budget.read(this,0);if(today==null)return null;
        if("device".equals(r.optString("kind"))&&"accepted".equals(r.optString("state"))&&r.optLong("until")>now&&today.total>=r.optInt("minutes")*60000L)return "совместный дневной лимит телефона · до полуночи или окончания задания";
        SharedPreferences prefs=getSharedPreferences("parental",0);
        if(prefs.getBoolean("dailyOn",true) && today.total>=AppPrefs.getLimitMin(this)*60000L)return "дневной лимит "+today.total/60000+" из "+AppPrefs.getLimitMin(this)+" мин · до 00:00";
        int minutes=new JSONObject(prefs.getString("perApp","{}")).optInt(pkg);
        if(minutes>0 && today.app(pkg)>=minutes*60000L)return "личный лимит "+today.app(pkg)/60000+" из "+minutes+" мин · до 00:00";

        if("accepted".equals(r.optString("state")) && r.optLong("until")>now && Budget.ids(r).contains(pkg)
            ){
            long used=Budget.used(this,r);
            if(used>=Budget.minutes(this,r)*60000L)return "общий лимит группы "+used/60000+" из "+Budget.minutes(this,r)+" мин · до полуночи или окончания задания";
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
