package com.example.kletb;

import android.app.*;
import android.content.Context;
import android.content.Intent;
import android.net.VpnService;
import android.os.*;
import java.io.IOException;
import java.util.*;
import org.json.JSONObject;

public class PauseNetwork extends VpnService {
    private ParcelFileDescriptor tunnel;
    private final Handler timer = new Handler(Looper.getMainLooper());

    /**
     * Есть ли сейчас принятое правило с паузой интернета, срок которого не истёк.
     * Срок сверяется с TrustedClock: перевод системных часов вперёд паузу не завершает.
     */
    static boolean pending(Context c) {
        try {
            JSONObject rule = new JSONObject(c.getSharedPreferences("budget", 0).getString("rule", "{}"));
            rule=RuleSet.find(rule,"internet","night");
            return "accepted".equals(rule.optString("state")) && rule.optLong("until") > TrustedClock.now(c)
                && Arrays.asList("internet", "night").contains(rule.optString("kind"));
        } catch (Exception e) {
            return false;
        }
    }

    /**
     * Восстановить паузу без участия пользователя (после перезагрузки или обновления).
     * Это возможно, только если согласие Android на VPN ещё действует:
     * VpnService.prepare() == null. Если согласие отозвано (пользователь выбрал
     * другой VPN или нажал «Забыть»), молча включить VPN нельзя: Android этого не
     * разрешает. Тогда показываем уведомление, которое ведёт в приложение.
     * @return true, если сервис запущен.
     */
    static boolean resume(Context c) {
        // Восстанавливаем, только если пользователь сам включил паузу и не выключал её.
        // Добровольная остановка (кнопка, уведомление, отключение VPN в настройках)
        // должна пережить перезагрузку. Иначе это навязанное, а не принятое ограничение.
        if (!wanted(c) || !pending(c)) return false;
        if (VpnService.prepare(c) != null) {
            askToRestore(c);
            return false;
        }
        Intent service = new Intent(c, PauseNetwork.class);
        // BOOT_COMPLETED входит в исключения Android 8+ и 12+: из него разрешено
        // запускать foreground-сервис из фона.
        if (Build.VERSION.SDK_INT >= 26) c.startForegroundService(service); else c.startService(service);
        return true;
    }

    /**
     * Флаг «пауза включена пользователем». Пишется при включении и выключении
     * расписания и читается при перезагрузке. Хранится рядом с правилом в "budget".
     */
    static void setWanted(Context c, boolean on) {
        c.getSharedPreferences("budget", 0).edit().putBoolean("pauseWanted", on).apply();
    }
    static boolean wanted(Context c) {
        return c.getSharedPreferences("budget", 0).getBoolean("pauseWanted", false);
    }

    private static void askToRestore(Context c) {
        NotificationManager manager = (NotificationManager) c.getSystemService(NOTIFICATION_SERVICE);
        Notification.Builder n;
        if (Build.VERSION.SDK_INT >= 26) {
            manager.createNotificationChannel(new NotificationChannel("pause", Strings.get(c,"Расписание Conmi"), NotificationManager.IMPORTANCE_LOW));
            n = new Notification.Builder(c, "pause");
        } else n = new Notification.Builder(c);
        PendingIntent open = PendingIntent.getActivity(c, 1, new Intent(c, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE);
        manager.notify(24, n.setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
            .setContentTitle(Strings.get(c,"Пауза интернета не восстановлена"))
            .setContentText(Strings.get(c,"Откройте Conmi и включите расписание снова"))
            .setContentIntent(open).setAutoCancel(true).build());
    }

    private final Runnable step = new Runnable(){public void run(){
        try{
            JSONObject rule=new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
            // Все сравнения идут по доверенному времени, а не по System.currentTimeMillis().
            // Иначе перевод часов вперёд досрочно заканчивал правило, а перевод на дневное
            // время выводил из ночного окна паузы.
            rule=RuleSet.find(rule,"internet","night");
            long now=TrustedClock.now(PauseNetwork.this);
            if(!"accepted".equals(rule.optString("state")) || rule.optLong("until")<=now || !Arrays.asList("internet","night").contains(rule.optString("kind"))){stopSelf();return;}
            Calendar cal=Calendar.getInstance();cal.setTimeInMillis(now);
            String clock=String.format(Locale.US,"%02d:%02d",cal.get(Calendar.HOUR_OF_DAY),cal.get(Calendar.MINUTE));
            String start=rule.getString("start"),end=rule.getString("end");
            // Окно может переходить через полночь; проверка — в ClockCore.inWindow (покрыта тестами).
            boolean paused=ClockCore.inWindow(clock,start,end);
            if(paused && tunnel==null){
                tunnel=new Builder().setSession("Conmi").addAddress("10.138.0.1",32).addAddress("fd35:cc::1",128)
                    .addRoute("0.0.0.0",0).addRoute("::",0).addDisallowedApplication(getPackageName()).establish();
                if(tunnel==null){stopSelf();return;}
            }else if(!paused)releaseTunnel();
            // После перезагрузки TrustedClock даёт нижнюю оценку времени. Conmi
            // исключён из туннеля, поэтому может свериться с сервером и во время паузы.
            TrustedClock.syncAsync(PauseNetwork.this);
            timer.postDelayed(this,Math.min(10000,Math.max(100,rule.getLong("until")-now)));
        }catch(Exception e){stopSelf();}
    }};
    private void releaseTunnel(){if(tunnel!=null){try{tunnel.close();}catch(IOException ignored){}tunnel=null;}}
    public int onStartCommand(Intent intent,int flags,int id){
        // Явная остановка из уведомления. Добровольный выход оставлен намеренно,
        // так что это поведение не меняем.
        if(intent!=null&&"stop".equals(intent.getAction())){setWanted(this,false);stopSelf();return START_NOT_STICKY;}
        // intent == null значит, что Android сам перезапустил сервис после того, как
        // убил процесс (START_STICKY ниже). Раньше в этом случае пауза завершалась.
        // Теперь продолжаем, если правило ещё действует.
        if(intent==null&&!(wanted(this)&&pending(this))){stopSelf();return START_NOT_STICKY;}
        NotificationManager manager=(NotificationManager)getSystemService(NOTIFICATION_SERVICE);
        Notification.Builder n;
        if(Build.VERSION.SDK_INT>=26){manager.createNotificationChannel(new NotificationChannel("pause",Strings.get(this,"Расписание Conmi"),NotificationManager.IMPORTANCE_LOW));n=new Notification.Builder(this,"pause");}
        else n=new Notification.Builder(this);
        PendingIntent stop=PendingIntent.getService(this,0,new Intent(this,PauseNetwork.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
        startForeground(23,n.setSmallIcon(android.R.drawable.ic_lock_idle_alarm).setContentTitle(Strings.get(this,"Расписание интернета Conmi")).setContentText(Strings.get(this,"Нажмите, чтобы остановить расписание")).setContentIntent(stop).setOngoing(true).build());
        timer.removeCallbacks(step);timer.post(step);
        // START_STICKY: если система выгрузит процесс из-за нехватки памяти, она
        // перезапустит сервис, и пауза не пропадёт незаметно. Раньше было START_NOT_STICKY.
        return START_STICKY;
    }
    // onRevoke: пользователь отключил VPN в системных настройках или включил другой
    // VPN. Это тоже добровольная остановка, поэтому после перезагрузки не восстанавливаем.
    public void onRevoke(){setWanted(this,false);stopSelf();}
    public void onDestroy(){timer.removeCallbacks(step);releaseTunnel();super.onDestroy();}
}
