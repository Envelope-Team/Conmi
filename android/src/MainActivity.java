package com.example.kletb;



import android.content.Intent;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.webkit.*;
import android.content.SharedPreferences;
import org.json.*;

import android.app.AlertDialog;
import android.app.Activity;

import java.util.Locale;

public class MainActivity extends Appearance {

    private WebView home;
    private boolean ready;
    private boolean nativeHome;
    private long nextRefresh;
    private SharedPreferences pair() { return getSharedPreferences("taskChat", MODE_PRIVATE); }
    private String guestRoom(){
        return pair().getString("guestRoom",pair().getString("invite","").isEmpty()?pair().getString("room",""):"");
    }
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final java.util.concurrent.ExecutorService meter=java.util.concurrent.Executors.newSingleThreadExecutor();
    private boolean reading;
    private final Runnable ticker=new Runnable(){public void run(){updateTimer();handler.postDelayed(this,5000);}};
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        nativeHome=!(this instanceof DemoActivity) && mountHome(this);
        if(nativeHome) ready=true;
        else {
        home = new WebView(this);
        setContentView(home);
        home.getSettings().setJavaScriptEnabled(true);
        home.getSettings().setDomStorageEnabled(true);
        home.getSettings().setAllowContentAccess(false);
        home.getSettings().setBlockNetworkLoads(true);
        home.setWebViewClient(new WebViewClient() {
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) { return true; }
            public void onPageFinished(WebView view, String url) {
                ready = true;
                refresh();
                updateTimer();
                consumeTab();
                if(MainActivity.this instanceof DemoActivity)home.evaluateJavascript("host".equals(Dashboard.role(MainActivity.this))?"preview=true;go('requests')":"go('join')",null);
            }
        });
        home.addJavascriptInterface(new Actions(), "Phone");
        home.loadUrl("file:///android_asset/home.html");
        }
        if(!nativeHome && Dashboard.role(this).isEmpty()) Dashboard.choose(this,()->recreate());
        // Однократно переводим PIN из открытого текста в хеш (см. PinGuard.migrate).
        // PBKDF2 занимает доли секунды, поэтому работаем в фоне, а не в onCreate напрямую.
        new Thread(() -> PinGuard.migrate(getApplicationContext())).start();
    }

    @Override
    protected void onResume() {
        super.onResume();
        // Сверяем доверенные часы с сервером, если давно этого не делали.
        // Частоту ограничивает TrustedClock, лишних запросов не будет.
        TrustedClock.syncAsync(this);

        refresh();
        updateTimer();
        syncMembers();
        if(nativeHome)consumeTab();
        handler.removeCallbacks(ticker);
        handler.postDelayed(ticker, 1000);
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(ticker);
    }

    @Override protected void onNewIntent(Intent intent){
        super.onNewIntent(intent);setIntent(intent);consumeTab();
    }
    private void consumeTab(){
        if(!ready || Dashboard.role(this).isEmpty())return;
        String tab=getIntent().getStringExtra("tab");if(tab==null)return;
        getIntent().removeExtra("tab");
        if("settings".equals(tab))openSettings(SettingsActivity.class);
        else if("chat".equals(tab))startActivity(new Intent(this,ChatActivity.class).putExtra("openChat",true));
        else if("demoJoin".equals(tab) && "participant".equals(Dashboard.role(this))){if(nativeHome)startActivity(new Intent(this,DemoActivity.class));else home.evaluateJavascript("go('join')",null);}
        else if(nativeHome)showHomeTab();else home.evaluateJavascript("preview=false;go('home')",null);
    }
    private void updateTimer(){
        if(!ready||reading||!"participant".equals(Dashboard.role(this)))return;
        if(nextRefresh>0 && TrustedClock.now(this)>=nextRefresh)refresh();
        reading=true;
        meter.execute(()->{
            UsageClock clock=Budget.read(this,0);int limit=AppPrefs.getLimitMin(this);
            boolean enabled=getSharedPreferences("parental",0).getBoolean("dailyOn",true);
            JSONObject rule=Dashboard.rule(this);
            boolean active=Dashboard.active(this,rule);
            JSONObject device=RuleSet.find(rule,"device");
            if(active && device.has("kind")){
                limit=enabled?Math.min(limit,device.optInt("minutes")):device.optInt("minutes");
                enabled=true;
            }
            long left=clock==null?-1:Math.max(0,limit*60-clock.total/1000);
            JSONObject usage=new JSONObject();
            try{
                JSONObject personal=Dashboard.object(getSharedPreferences("parental",0).getString("perApp","{}"));
                for(java.util.Iterator<String> it=personal.keys();clock!=null && it.hasNext();){
                    String id=it.next();usage.put(id,clock.app(id)/60000);
                }
                for(JSONObject item:RuleSet.items(rule))if(active && "apps".equals(item.optString("kind"))){
                    long group=Budget.used(this,item);
                    if(group>=0)usage.put(nativeHome?RuleSet.usageKey(item):"@group",group/60000);
                }
            }catch(JSONException ignored){}
            final int minutes=limit;
            final boolean isEnabled=enabled;
            runOnUiThread(()->{
                reading=false;if(isDestroyed())return;
                if(nativeHome)clockChanged(left,minutes,isEnabled,usage);
                else home.evaluateJavascript("clock("+left+","+minutes+","+isEnabled+","+usage+")",null);
            });
        });
    }
    private String nightHours() {
        return String.format(Locale.ROOT,"%02d:00–%02d:00",AppPrefs.getNightFrom(this),AppPrefs.getNightTo(this));
    }

    private void refresh() {
        if (!ready) return;
        try {
            JSONObject state = new JSONObject();
            state.put("role",Dashboard.role(this));
            state.put("theme",current(this));
            state.put("members",members());
            state.put("usageAllowed",Budget.allowed(this));
            state.put("service",LimitActivity.service(this));

            String guest=guestRoom();
            state.put("guest",!guest.isEmpty());

            JSONArray rows = new JSONArray();

            if (AppPrefs.isNightOn(this)) rows.put(new JSONArray().put("Время сна").put(nightHours()));
            JSONObject personal=new JSONObject(getSharedPreferences("parental",0).getString("perApp","{}"));
            java.util.Iterator<String> it=personal.keys();
            while(it.hasNext()){String id=it.next();int m=personal.optInt(id);if(m<=0)continue;
                String name=id;try{name=getPackageManager().getApplicationLabel(getPackageManager().getApplicationInfo(id,0)).toString();}catch(android.content.pm.PackageManager.NameNotFoundException ignored){}
                rows.put(new JSONArray().put(name).put(m+" "+tr("мин/день")).put(id).put(m));}
            JSONObject rule = new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
            nextRefresh = 0;
            if ("accepted".equals(rule.optString("state")) && rule.optLong("until") > TrustedClock.now(this)) {
                nextRefresh = rule.optLong("until");
                String kind = rule.optString("kind");

                for(JSONObject item:RuleSet.items(rule)){
                    JSONArray row=new JSONArray().put(Dashboard.title(item)).put(Dashboard.value(this,item));
                    if("apps".equals(item.optString("kind")))row.put(nativeHome?RuleSet.usageKey(item):"@group").put(Budget.minutes(this,item));
                    rows.put(row);
                }
                state.put("until",nextRefresh);
            }
            state.put("rows",rows);
            if(nativeHome)dashboardChanged(state);else home.evaluateJavascript("render("+state.toString()+")",null);
        } catch (JSONException e) { android.util.Log.e("Conmi","Ошибка чтения правил",e); }
    }

    private final java.util.concurrent.ExecutorService directory=java.util.concurrent.Executors.newSingleThreadExecutor();
    private JSONArray members() throws JSONException {
        SharedPreferences contacts=Dashboard.contacts(this);
        JSONArray list=new JSONArray();
        for(String id:Dashboard.outgoing(this)){
            JSONObject m=new JSONObject();
            m.put("id",id).put("name",contacts.getString("name."+id,tr("Участник")+" · "+id.substring(0,Math.min(4,id.length()))));
            m.put("invitationTitle",contacts.getString("invitationTitle."+id,""));
            m.put("accepted",contacts.getBoolean("accepted."+id,false));
            m.put("known",contacts.contains("rule."+id));
            JSONObject rule=Dashboard.object(contacts.getString("rule."+id,"{}"));
            if(Dashboard.active(this,rule)){
                JSONArray rows=new JSONArray();
                for(JSONObject item:RuleSet.items(rule))rows.put(new JSONArray().put(Dashboard.title(item)).put(Dashboard.value(this,item)));
                m.put("rows",rows);
                m.put("until",rule.optLong("until"));
            }
            list.put(m);
        }
        return list;
    }
    private void syncMembers(){
        if("host".equals(Dashboard.role(this)))for(String id:Dashboard.outgoing(this))syncRoom(id,false);
    }
    private void syncRoom(String id,boolean detail){
        directory.execute(()->{
            java.net.HttpURLConnection conn=null;
            try{
                conn=(java.net.HttpURLConnection)new java.net.URL(pair().getString("base","https://api.pleta.org")+"/"+id+(detail?"/read":"/meta")).openConnection();
                conn.setInstanceFollowRedirects(false);conn.setRequestMethod("POST");
                conn.setConnectTimeout(3500);conn.setReadTimeout(3500);conn.setDoOutput(true);
                conn.setRequestProperty("Authorization","Bearer "+pair().getString("token",""));
                conn.setRequestProperty("Content-Type","application/json");
                try(java.io.OutputStream out=conn.getOutputStream()){out.write(new byte[]{123,125});}
                if(conn.getResponseCode()!=200)return;
                StringBuilder body=new StringBuilder();
                try(java.io.BufferedReader in=new java.io.BufferedReader(new java.io.InputStreamReader(conn.getInputStream(),"UTF-8"))){
                    String line;while((line=in.readLine())!=null)body.append(line);
                }
                JSONObject data=new JSONObject(body.toString());
                runOnUiThread(()->{
                    if(isDestroyed() || !Dashboard.outgoing(this).contains(id))return;
                    SharedPreferences.Editor edit=Dashboard.contacts(this).edit();
                    edit.putBoolean("accepted."+id,data.optBoolean("accepted")).putBoolean("closed."+id,data.optBoolean("declined"));
                    String name=data.optString(detail?"guestName":"name");
                    if(!name.isEmpty())edit.putString("name."+id,name);
                    if(detail && data.has("rule"))edit.putString("rule."+id,data.isNull("rule")?"{}":data.optJSONObject("rule").toString());
                    edit.apply();refresh();
                });
            }catch(Exception ignored){/* Keep the last confirmed state offline. */}
            finally{if(conn!=null)conn.disconnect();}
        });
    }

    public class Actions {
        @JavascriptInterface public String language(){return Strings.lang(MainActivity.this);}
        @JavascriptInterface public String dictionary(){return Strings.words(MainActivity.this).toString();}
        @JavascriptInterface public void member(String id,String action){
            runOnUiThread(()->{
                if(!"host".equals(Dashboard.role(MainActivity.this)) || !Dashboard.outgoing(MainActivity.this).contains(id))return;
                if("profile".equals(action)){syncRoom(id,true);return;}
                if("edit".equals(action)){
                    startActivity(new Intent(MainActivity.this,RuleActivity.class).putExtra("hostRoom",id));return;
                }
                startActivity(new Intent(MainActivity.this,ChatActivity.class).putExtra("dashboardRoom",id));
            });
        }
        @JavascriptInterface public void open(String action) {
            runOnUiThread(() -> {
                switch (action) {
                    case "invitations":case "invite":case "join":
                        startActivity(new Intent(MainActivity.this,ChatActivity.class).putExtra("dashboardAction",action));break;
                    case "access":startActivity(new Intent(android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS));break;
                    case "chat": startActivity(new Intent(MainActivity.this,ChatActivity.class).putExtra("openChat",true));break;
                    case "tasks": startActivity(new Intent(MainActivity.this,ChatActivity.class)); break;
                    case "limits": case "schedule":
                        if("participant".equals(Dashboard.role(MainActivity.this)))openSettings(LimitActivity.class);break;
                    case "settings":openSettings(SettingsActivity.class);break;

                    case "notifications":
                        if (!guestRoom().isEmpty()) startActivity(new Intent(MainActivity.this,RuleActivity.class).putExtra("guestRoom",guestRoom()));
                        else if (pair().getString("room","").isEmpty()) showMessage("Новых предложений нет. Приглашение можно открыть во вкладке «Задания».");
                        else if (pair().getString("invite","").isEmpty()) startActivity(new Intent(MainActivity.this,RuleActivity.class));
                        else startActivity(new Intent(MainActivity.this,ChatActivity.class));
                        break;
                }
            });
        }
    }

    @Override public void onBackPressed(){
        if(nativeHome){if(!homeBack())super.onBackPressed();return;}
        if(!ready){super.onBackPressed();return;}
        home.evaluateJavascript("back()",result->{
            if(!"true".equals(result) && !isFinishing())super.onBackPressed();
        });
    }

    protected void onDestroy() {
        if(home!=null){home.removeJavascriptInterface("Phone");home.destroy();}
        directory.shutdownNow();meter.shutdownNow();
        super.onDestroy();
    }

    private void showMessage(String text) {
        new AlertDialog.Builder(this)
                .setMessage(text)
                .setPositiveButton("OK", null)
                .show();
    }

    private void openSettings(Class<?> target) {
        // Проверка PIN, ограничение попыток и хеширование вынесены в PinGuard.
        // Если настройки не закрыты PIN, экран откроется сразу.
        PinGuard.ask(this, tr("Введите PIN"), () -> startActivity(new Intent(this, target)));
    }
}



