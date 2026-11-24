package com.example.kletb;

import android.app.*;
import android.content.Intent;
import android.net.VpnService;
import android.os.*;
import java.io.IOException;
import java.util.*;
import org.json.JSONObject;

public class PauseNetwork extends VpnService {
    private ParcelFileDescriptor tunnel;
    private final Handler timer = new Handler();
    private final Runnable step = new Runnable(){public void run(){
        try{
            JSONObject rule=new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
            if(!"accepted".equals(rule.optString("state")) || rule.optLong("until")<=System.currentTimeMillis() || !Arrays.asList("internet","night").contains(rule.optString("kind"))){stopSelf();return;}
            Calendar now=Calendar.getInstance();
            String clock=String.format(Locale.US,"%02d:%02d",now.get(Calendar.HOUR_OF_DAY),now.get(Calendar.MINUTE));
            String start=rule.getString("start"),end=rule.getString("end");
            boolean after=clock.compareTo(start)>=0,before=clock.compareTo(end)<0;
            boolean paused=start.compareTo(end)<0?after&&before:after||before;
            if(paused && tunnel==null){
                tunnel=new Builder().setSession("Conmi").addAddress("10.138.0.1",32).addAddress("fd35:cc::1",128)
                    .addRoute("0.0.0.0",0).addRoute("::",0).addDisallowedApplication(getPackageName()).establish();
                if(tunnel==null){stopSelf();return;}
            }else if(!paused)releaseTunnel();
            timer.postDelayed(this,Math.min(10000,Math.max(100,rule.getLong("until")-System.currentTimeMillis())));
        }catch(Exception e){stopSelf();}
    }};
    private void releaseTunnel(){if(tunnel!=null){try{tunnel.close();}catch(IOException ignored){}tunnel=null;}}
    public int onStartCommand(Intent intent,int flags,int id){
        if(intent==null||"stop".equals(intent.getAction())){stopSelf();return START_NOT_STICKY;}
        NotificationManager manager=(NotificationManager)getSystemService(NOTIFICATION_SERVICE);
        Notification.Builder n;
        if(Build.VERSION.SDK_INT>=26){manager.createNotificationChannel(new NotificationChannel("pause","Расписание Conmi",NotificationManager.IMPORTANCE_LOW));n=new Notification.Builder(this,"pause");}
        else n=new Notification.Builder(this);
        PendingIntent stop=PendingIntent.getService(this,0,new Intent(this,PauseNetwork.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
        startForeground(23,n.setSmallIcon(android.R.drawable.ic_lock_idle_alarm).setContentTitle("Расписание интернета Conmi").setContentText("Нажмите, чтобы остановить расписание").setContentIntent(stop).setOngoing(true).build());
        timer.removeCallbacks(step);timer.post(step);return START_NOT_STICKY;
    }
    public void onRevoke(){stopSelf();}
    public void onDestroy(){timer.removeCallbacks(step);releaseTunnel();super.onDestroy();}
}
