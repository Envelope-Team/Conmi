package com.example.kletb;
import android.app.*;
import android.content.*;
import android.content.pm.*;
import android.os.Bundle;
import android.provider.Settings;
import android.webkit.*;
import org.json.*;
import java.io.*;
import java.net.*;
import java.util.*;
import java.util.concurrent.*;

public class RuleActivity extends Appearance {
    private WebView web;
    private String selectedRoom;
    private boolean isOwner;
    private SharedPreferences pair;
    private final ExecutorService io=Executors.newSingleThreadExecutor();
    protected void onCreate(Bundle state){
        super.onCreate(state); pair=getSharedPreferences("taskChat",MODE_PRIVATE);
        selectedRoom=getIntent().getStringExtra("guestRoom");
        isOwner=selectedRoom==null&&!pair.getString("invite","").isEmpty();
        if(selectedRoom==null)selectedRoom=pair.getString("room","");
        web=new WebView(this);setContentView(web);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setAllowContentAccess(false);
        web.getSettings().setBlockNetworkLoads(true);
        web.setWebViewClient(new WebViewClient(){
            public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest r){return true;}
            public boolean shouldOverrideUrlLoading(WebView v,String url){return true;}
        });
        web.addJavascriptInterface(new Bridge(),"Phone");
        web.loadUrl("file:///android_asset/tasks.html");
    }
    private void startPause(){Intent service=new Intent(this,PauseNetwork.class);if(android.os.Build.VERSION.SDK_INT>=26)startForegroundService(service);else startService(service);}
    protected void onActivityResult(int request,int result,Intent data){super.onActivityResult(request,result,data);if(request!=7)return;if(result==RESULT_OK)startPause();else PauseNetwork.setWanted(this,false);/* пользователь отказал в разрешении VPN, значит после перезагрузки восстанавливать нечего */}
    public class Bridge {
        // Запоминаем выбор пользователя: BootReceiver восстановит паузу после
        // перезагрузки, только если она была включена и не выключалась вручную.
        @JavascriptInterface public void pause(boolean enable){runOnUiThread(()->{PauseNetwork.setWanted(RuleActivity.this,enable);if(!enable){stopService(new Intent(RuleActivity.this,PauseNetwork.class));return;}Intent ask=android.net.VpnService.prepare(RuleActivity.this);if(ask==null)startPause();else startActivityForResult(ask,7);});}
        // Доверенное время для страницы tasks.html. Иначе JS по Date.now() считал бы
        // задание завершённым после перевода часов и прятал кнопку включения паузы.
        @JavascriptInterface public long now(){return TrustedClock.now(RuleActivity.this);}
        @JavascriptInterface public String theme(){return Appearance.current(RuleActivity.this);}
        @JavascriptInterface public boolean owner(){return isOwner;}
        @JavascriptInterface public String catalog() throws JSONException {
            return Catalog.scan(RuleActivity.this,false).toString();
        }
        @JavascriptInterface public void permissions(String which){runOnUiThread(()->startActivity(new Intent(which.equals("usage")?Settings.ACTION_USAGE_ACCESS_SETTINGS:Settings.ACTION_ACCESSIBILITY_SETTINGS)));}
        @JavascriptInterface public void back(){runOnUiThread(()->finish());}
        @JavascriptInterface public String used(String raw)throws Exception{return Long.toString(Budget.used(RuleActivity.this,new JSONObject(raw)));}
        @JavascriptInterface public void request(String action,String raw){
            if(!Arrays.asList("read","catalog","propose","decide").contains(action))return;
            io.execute(()->{
                HttpURLConnection c=null;String response="null";int code=0;
                try{
                    c=(HttpURLConnection)new URL(pair.getString("base","")+"/"+selectedRoom+"/"+action).openConnection();
                    c.setInstanceFollowRedirects(false);c.setRequestMethod("POST");c.setConnectTimeout(9000);c.setReadTimeout(9000);c.setDoOutput(true);
                    c.setRequestProperty("Authorization","Bearer "+pair.getString("token",""));c.setRequestProperty("Content-Type","application/json");
                    try(OutputStream out=c.getOutputStream()){out.write(raw.getBytes("UTF-8"));}
                    code=c.getResponseCode();
                    // Заголовок Date ответа сервера служит опорой для доверенных часов.
                    TrustedClock.sync(RuleActivity.this,c.getDate());
                    if(code==200)try(BufferedReader br=new BufferedReader(new InputStreamReader(c.getInputStream(),"UTF-8"))){
                        StringBuilder buf=new StringBuilder();String line;while((line=br.readLine())!=null)buf.append(line);
                        JSONObject data=new JSONObject(buf.toString());
                        if(!owner()){JSONObject rule=data.optJSONObject("rule");getSharedPreferences("budget",0).edit().putString("rule",rule==null?"{}":rule.toString()).apply();}
                        response=data.toString();
                    }
                }catch(Exception ignored){}finally{if(c!=null)c.disconnect();}
                String js="receive("+code+","+response+")";runOnUiThread(()->{if(!isDestroyed())web.evaluateJavascript(js,null);});
            });
        }
    }
    protected void onDestroy(){web.removeJavascriptInterface("Phone");web.destroy();io.shutdownNow();super.onDestroy();}
}

