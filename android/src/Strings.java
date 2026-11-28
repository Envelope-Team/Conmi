package com.example.kletb;
import android.content.Context;
import org.json.JSONObject;
import java.io.*;
import java.util.Locale;

final class Strings {
    static final String[] tags={"en","ru","de","it","es","ar","zh","ja","ko","fr"};
    static final String[] languages={"English","Русский","Deutsch","Italiano","Español","العربية","简体中文","日本語","한국어","Français"};
    private static JSONObject catalog;
    static String lang(Context c){return c.getSharedPreferences("appearance",0).getString("language","ru");}
    static synchronized JSONObject words(Context c){
        if(catalog==null){
            try(BufferedReader r=new BufferedReader(new InputStreamReader(c.getAssets().open("strings.json"),"UTF-8"))){
                StringBuilder s=new StringBuilder();String line;
                while((line=r.readLine())!=null)s.append(line);
                catalog=new JSONObject(s.toString());
            }catch(Exception e){throw new IllegalStateException("Cannot load Conmi translations",e);}
        }
        JSONObject words=catalog.optJSONObject(lang(c));
        return words==null?catalog.optJSONObject("ru"):words;
    }
    static String get(Context c,String key){return words(c).optString(key,key);}
}