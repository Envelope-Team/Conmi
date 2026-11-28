package com.example.kletb;

import android.content.*;
import android.os.Bundle;
import android.webkit.*;
import android.provider.Settings;
import org.json.*;
import java.util.Iterator;

public class LimitActivity extends Appearance {
    WebView web;
    android.content.SharedPreferences prefs;
    private boolean ready,nativeLimits;
    static boolean service(Context c){
        String enabled=Settings.Secure.getString(c.getContentResolver(),Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES);
        ComponentName service=new ComponentName(c,LimitNotice.class);
        if(enabled!=null)for(String entry:enabled.split(":"))if(service.equals(ComponentName.unflattenFromString(entry)))return true;
        return false;
    }
    static boolean locked(Context c){
        try{JSONObject rule=new JSONObject(c.getSharedPreferences("budget",0).getString("rule","{}"));
            // Срок задания сверяем с доверенным временем: если перевести системные часы
            // вперёд, редактор лимитов раньше срока не откроется.
            return "accepted".equals(rule.optString("state"))&&rule.optLong("until")>TrustedClock.now(c);
        }catch(JSONException e){return false;}
    }
    protected void onCreate(Bundle state){
        super.onCreate(state);prefs=getSharedPreferences("parental",0);
        if(locked(this)){android.widget.Toast.makeText(this,"Лимиты защищены до конца задания",1).show();finish();return;}
        nativeLimits=mountLimits(this);if(nativeLimits)return;
        web=new WebView(this);setContentView(web);web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setAllowContentAccess(false);web.getSettings().setBlockNetworkLoads(true);
        web.setWebViewClient(new WebViewClient(){
            public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest req){return true;}
            public void onPageFinished(WebView v,String url){ready=true;permissions();}
        });
        web.addJavascriptInterface(new Bridge(),"Phone");web.loadUrl("file:///android_asset/limits.html");
    }
    void permissions(){if(ready)web.evaluateJavascript("permissions("+Budget.allowed(this)+","+service(this)+")",null);}
    protected void onResume(){super.onResume();if(nativeLimits)limitsResumed();else permissions();}
    public void onBackPressed(){if(nativeLimits || web==null)super.onBackPressed();else web.evaluateJavascript("back()",null);}
    public class Bridge {
        @JavascriptInterface public String language(){return Strings.lang(LimitActivity.this);}
        @JavascriptInterface public String dictionary(){return Strings.words(LimitActivity.this).toString();}
        @JavascriptInterface public String load()throws JSONException{
            return new JSONObject().put("theme",current(LimitActivity.this)).put("daily",AppPrefs.getLimitMin(LimitActivity.this))
                .put("dailyOn",prefs.getBoolean("dailyOn",true)).put("apps",new JSONObject(prefs.getString("perApp","{}")))
                .put("night",AppPrefs.isNightOn(LimitActivity.this)).put("from",AppPrefs.getNightFrom(LimitActivity.this))
                .put("to",AppPrefs.getNightTo(LimitActivity.this)).put("group",new JSONObject(getSharedPreferences("budget",0).getString("rule","{}"))).toString();
        }
        @JavascriptInterface public void scan(){
            new Thread(()->{try {
                String rows=Catalog.scan(LimitActivity.this,true).toString();
                runOnUiThread(()->{if(!isDestroyed())web.evaluateJavascript("catalog("+rows+")",null);});
            }catch(Exception e){runOnUiThread(()->{if(!isDestroyed())web.evaluateJavascript("scanFailed()",null);});}}).start();
        }
        @JavascriptInterface public void allow(boolean usage){runOnUiThread(()->startActivity(new Intent(usage?Settings.ACTION_USAGE_ACCESS_SETTINGS:Settings.ACTION_ACCESSIBILITY_SETTINGS)));}
        @JavascriptInterface public void close(){runOnUiThread(()->finish());}
        @JavascriptInterface public boolean save(String raw){
            try{
                if(locked(LimitActivity.this))return false;
                JSONObject s=new JSONObject(raw),apps=s.getJSONObject("apps");int d=s.getInt("daily"),from=s.getInt("from"),to=s.getInt("to");
                if(!valid(d)||from<0||from>23||to<0||to>23||s.getBoolean("night")&&from==to)return false;
                Iterator<String> ids=apps.keys();while(ids.hasNext()){int m=apps.getInt(ids.next());if(m!=0&&!valid(m))return false;}
                return prefs.edit().putBoolean("dailyOn",s.getBoolean("dailyOn")).putInt("limitMin",d).putString("perApp",apps.toString())
                    .putBoolean("nightOn",s.getBoolean("night")).putInt("nightFrom",from).putInt("nightTo",to).commit();
            }catch(JSONException e){return false;}
        }
        private boolean valid(int n){return n>=15&&n<=840&&n%15==0;}
    }
}
