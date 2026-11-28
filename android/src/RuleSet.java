package com.example.kletb;

import org.json.JSONArray;
import org.json.JSONObject;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/** Old single rules and the versioned invitation share one atomic preference. */
final class RuleSet {
    static List<JSONObject> items(JSONObject rule) {
        if(rule==null)return Collections.emptyList();
        if(!"bundle".equals(rule.optString("kind")))return Collections.singletonList(rule);
        List<JSONObject> result=new ArrayList<>();
        JSONArray array=rule.optJSONArray("items");
        for(int i=0;array!=null && i<array.length();i++){
            JSONObject item=array.optJSONObject(i);
            if(item!=null)result.add(item);
        }
        return result;
    }
    static JSONObject find(JSONObject rule,String... kinds){
        for(JSONObject item:items(rule))for(String kind:kinds)
            if(kind.equals(item.optString("kind")))return item;
        return new JSONObject();
    }
    static boolean matches(JSONObject plan,JSONObject app){
        return "Все приложения".equals(plan.optString("group")) || plan.optString("group").equals(app.optString("group"));
    }
    static String usageKey(JSONObject item){return "@group."+item.optString("id");}
}