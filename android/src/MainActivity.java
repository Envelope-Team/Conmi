package com.example.kletb;



import android.content.Intent;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.InputType;
import android.widget.EditText;
import android.webkit.*;
import android.content.SharedPreferences;
import org.json.*;
import android.widget.Toast;

import android.app.AlertDialog;
import android.app.Activity;

import java.util.Locale;

public class MainActivity extends Appearance {

    private WebView home;
    private boolean ready;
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
        home = new WebView(this);
        setContentView(home);
        home.getSettings().setJavaScriptEnabled(true);
        home.getSettings().setAllowContentAccess(false);
        home.getSettings().setBlockNetworkLoads(true);
        home.setWebViewClient(new WebViewClient() {
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) { return true; }
            public void onPageFinished(WebView view, String url) {
                ready = true;
                refresh();
                updateTimer();
            }
        });
        home.addJavascriptInterface(new Actions(), "Phone");
        home.loadUrl("file:///android_asset/home.html");
    }

    @Override
    protected void onResume() {
        super.onResume();

        refresh();
        updateTimer();
        handler.removeCallbacks(ticker);
        handler.postDelayed(ticker, 1000);
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(ticker);
    }

    private void updateTimer(){
        if(!ready||reading)return;
        if(nextRefresh>0 && System.currentTimeMillis()>=nextRefresh)refresh();
        reading=true;
        meter.execute(()->{
            UsageClock clock=Budget.read(this,0);int limit=AppPrefs.getLimitMin(this);
            boolean enabled=getSharedPreferences("parental",0).getBoolean("dailyOn",true);
            long left=clock==null?-1:Math.max(0,limit*60-clock.total/1000);
            runOnUiThread(()->{reading=false;if(!isDestroyed())home.evaluateJavascript("clock("+left+","+limit+","+enabled+")",null);});
        });
    }
    private String nightHours() {
        return String.format(Locale.ROOT,"%02d:00–%02d:00",AppPrefs.getNightFrom(this),AppPrefs.getNightTo(this));
    }

    private void refresh() {
        if (!ready) return;
        try {
            JSONObject state = new JSONObject();
            SharedPreferences last=getSharedPreferences("lastLimit",0);
            state.put("groupHit",last.getBoolean("group",false));state.put("last",last.getString("text",""));state.put("lastAt",last.getLong("at",0));
            state.put("locked",LimitActivity.locked(this));
            state.put("service",LimitActivity.service(this));
            state.put("theme", Appearance.current(this));
            String guest=guestRoom();
            state.put("guest",!guest.isEmpty());
            state.put("author",getSharedPreferences("taskContacts",0).getString("name."+guest,""));
            JSONArray rows = new JSONArray();
            if(getSharedPreferences("parental",0).getBoolean("dailyOn",true))rows.put(new JSONArray().put("Дневной лимит").put(AppPrefs.getLimitMin(this)+" мин"));
            if (AppPrefs.isNightOn(this)) rows.put(new JSONArray().put("Ночное время").put(nightHours()));
            JSONObject personal=new JSONObject(getSharedPreferences("parental",0).getString("perApp","{}"));
            java.util.Iterator<String> it=personal.keys();
            while(it.hasNext()){String id=it.next();int m=personal.optInt(id);if(m<=0)continue;
                String name=id;try{name=getPackageManager().getApplicationLabel(getPackageManager().getApplicationInfo(id,0)).toString();}catch(android.content.pm.PackageManager.NameNotFoundException ignored){}
                rows.put(new JSONArray().put(name).put(m+" мин в день"));}
            JSONObject rule = new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"));
            nextRefresh = 0;
            if ("accepted".equals(rule.optString("state")) && rule.optLong("until") > System.currentTimeMillis()) {
                nextRefresh = rule.optLong("until");
                String kind = rule.optString("kind");
                String name = "device".equals(kind)?"Лимит телефона":"block".equals(kind)?"Блокировка приложений":"apps".equals(kind) ? "Приложения" : "internet".equals(kind) ? "Пауза в интернете" : "night".equals(kind) ? "Время сна" : "Задание";
                String value = "device".equals(kind)?rule.optInt("minutes")+" мин в день":"block".equals(kind)?"до "+android.text.format.DateFormat.getTimeFormat(this).format(new java.util.Date(nextRefresh)):"apps".equals(kind) ? rule.optInt("minutes")+" мин в день" : "text".equals(kind) ? rule.optString("note") : rule.optString("start")+"–"+rule.optString("end");
                rows.put(new JSONArray().put(name).put(value));
                state.put("until",nextRefresh);
            }
            state.put("rows",rows);
            home.evaluateJavascript("render("+state.toString()+")",null);
        } catch (JSONException e) { android.util.Log.e("Conmi","Ошибка чтения правил",e); }
    }

    public class Actions {
        @JavascriptInterface public void open(String action) {
            runOnUiThread(() -> {
                switch (action) {
                    case "access":startActivity(new Intent(android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS));break;
                    case "chat": startActivity(new Intent(MainActivity.this,ChatActivity.class).putExtra("openChat",true));break;
                    case "tasks": startActivity(new Intent(MainActivity.this,ChatActivity.class)); break;
                    case "limits": openSettings(LimitActivity.class);break;
                    case "settings":openSettings(SettingsActivity.class);break;
                    case "schedule": openSettings(LimitActivity.class); break;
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

    protected void onDestroy() {
        home.removeJavascriptInterface("Phone");
        meter.shutdownNow();home.destroy();
        super.onDestroy();
    }

    private void showMessage(String text) {
        new AlertDialog.Builder(this)
                .setMessage(text)
                .setPositiveButton("OK", null)
                .show();
    }

    private void openSettings(Class<?> target) {
        if (!AppPrefs.isLocked(this)) {
            startActivity(new Intent(this,target));
            return;
        }
        EditText input = new EditText(this);
        input.setInputType(InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_VARIATION_PASSWORD);
        new AlertDialog.Builder(this)
                .setTitle("Введите PIN")
                .setView(input)
                .setPositiveButton("OK", (d, w) -> {
                    if (AppPrefs.getPin(this).equals(input.getText().toString())) {
                        startActivity(new Intent(this,target));
                    } else {
                        Toast.makeText(this, "Неверный PIN", Toast.LENGTH_SHORT).show();
                    }
                })
                .setNegativeButton("Отмена", null)
                .show();
    }
}



