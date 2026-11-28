package com.example.kletb;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.widget.Toast;
import org.json.*;
import java.util.*;

final class Dashboard {
    static final int CAPACITY = 10;
    static String role(Context c) { return c.getSharedPreferences("dashboard",0).getString("role",""); }
    static SharedPreferences contacts(Context c) { return c.getSharedPreferences("taskContacts",0); }
    static List<String> outgoing(Context c) {
        SharedPreferences p = contacts(c);
        List<String> rooms = new ArrayList<>();
        for (String key : p.getAll().keySet()) {
            if (key.startsWith("invite.") && !p.getString(key,"").isEmpty() && !p.getBoolean("closed."+key.substring(7),false))
                rooms.add(key.substring(7));
        }
        SharedPreferences chat=c.getSharedPreferences("taskChat",0);
        String legacy=chat.getString("room","");
        if (!legacy.isEmpty() && !p.contains("invite."+legacy) && !chat.getString("invite","").isEmpty()) rooms.add(legacy);
        Collections.sort(rooms);
        return rooms;
    }
    static JSONObject object(String value) {
        try { return new JSONObject(value); } catch (JSONException e) { return new JSONObject(); }
    }
    static JSONObject rule(Context c) { return object(c.getSharedPreferences("budget",0).getString("rule","{}")); }
    static boolean active(Context c,JSONObject r) {
        return "accepted".equals(r.optString("state")) && r.optLong("until")>TrustedClock.now(c);
    }
    static String restriction(Context c, String next) {
        SharedPreferences p=c.getSharedPreferences("parental",0), chat=c.getSharedPreferences("taskChat",0);
        boolean first=role(c).isEmpty();
        boolean incoming=!chat.getString("guestRoom",chat.getString("invite","").isEmpty()?chat.getString("room",""):"").isEmpty()
            || !chat.getString("joining","").isEmpty();
        boolean local=p.getBoolean("dailyOn",!first || p.contains("limitMin") || LimitActivity.service(c))
            || AppPrefs.isNightOn(c) || active(c,rule(c));
        JSONObject apps=object(p.getString("perApp","{}"));
        for(Iterator<String> i=apps.keys();i.hasNext();) local |= apps.optInt(i.next())>0;
        if ((!first || (next.equals("host") && outgoing(c).isEmpty())) && (local || incoming))
            return "Сначала отключите личные лимиты и завершите активную связь в настройках чата.";
        if ((!first || (next.equals("participant") && !incoming && !local)) && !outgoing(c).isEmpty())
            return "Сначала завершите связи и закройте приглашения в разделе чатов.";
        return "";
    }
    private static boolean freshDevice(Activity a){
        SharedPreferences local=a.getSharedPreferences("parental",0);
        if(!local.getAll().isEmpty() || LimitActivity.service(a) || !outgoing(a).isEmpty()
            || !a.getSharedPreferences("taskChat",0).getString("room","").isEmpty())return false;
        try {
            android.content.pm.PackageInfo app=a.getPackageManager().getPackageInfo(a.getPackageName(),0);
            return app.firstInstallTime==app.lastUpdateTime;
        } catch(android.content.pm.PackageManager.NameNotFoundException ignored){return false;}
    }
    static boolean select(Activity a,String next) {
        if(!"host".equals(next) && !"participant".equals(next))return false;
        if(next.equals(role(a)))return true;
        String reason=restriction(a,next);
        if(!reason.isEmpty()){Toast.makeText(a,Strings.get(a,reason),Toast.LENGTH_LONG).show();return false;}
        if(role(a).isEmpty() && freshDevice(a))
            a.getSharedPreferences("parental",0).edit().putBoolean("dailyOn",false).apply();
        a.getSharedPreferences("dashboard",0).edit().putString("role",next).apply();
        return true;
    }
    static void choose(Activity a, Runnable done) {
        if(a instanceof UiActivity && ((UiActivity)a).showRolePrompt(done))return;
        boolean first=role(a).isEmpty();
        android.app.Dialog dialog=new android.app.Dialog(a);
        android.widget.LinearLayout panel=new android.widget.LinearLayout(a);
        int pad=Math.round(22*a.getResources().getDisplayMetrics().density);
        panel.setPadding(pad,pad,pad,pad);panel.setOrientation(1);
        android.graphics.drawable.GradientDrawable backdrop=new android.graphics.drawable.GradientDrawable(
            android.graphics.drawable.GradientDrawable.Orientation.TL_BR,"graphite".equals(Appearance.current(a))?new int[]{0xff252c35,0xff384350}:"light".equals(Appearance.current(a))?new int[]{0xfffff8fa,0xfff9e9ef}:new int[]{0xffe9f5ff,0xffdfecf9});
        backdrop.setCornerRadius(pad);panel.setBackground(backdrop);
        android.widget.TextView heading=new android.widget.TextView(a);
        boolean dark="graphite".equals(Appearance.current(a));
        heading.setText("♡  Conmi\n\n"+Strings.get(a,"Как вы будете пользоваться Conmi?"));
        heading.setTextColor(dark?-1:0xff283646);heading.setTextSize(23);heading.setGravity(17);
        panel.addView(heading);
        String[] roles={"Я управляю","Я участник"};
        String[] descriptions={"Предлагаю правила и управляю ограничениями","Принимаю правила и слежу за своим временем"};
        for(int i=0;i<roles.length;i++){
            String next=i==0?"host":"participant";
            android.widget.LinearLayout tile=new android.widget.LinearLayout(a);
            tile.setOrientation(1);tile.setPadding(pad,pad/2,pad,pad/2);
            android.graphics.drawable.GradientDrawable bg=new android.graphics.drawable.GradientDrawable();
            bg.setColor(dark?0xff404b58:0xffffffff);bg.setCornerRadius(pad);tile.setBackground(bg);
            android.widget.LinearLayout.LayoutParams lp=new android.widget.LinearLayout.LayoutParams(-1,-2);
            lp.topMargin=pad/2;panel.addView(tile,lp);
            android.widget.TextView title=new android.widget.TextView(a),sub=new android.widget.TextView(a);
            title.setText(Strings.get(a,roles[i]));title.setTextColor(dark?0xffc5e0f5:0xff31577b);title.setTextSize(19);
            sub.setText(Strings.get(a,descriptions[i]));sub.setTextColor(dark?0xffe0e7ed:0xff526273);sub.setTextSize(14);
            tile.addView(title);tile.addView(sub);tile.setFocusable(true);
            tile.setOnClickListener(v->{
                if(select(a,next)){dialog.dismiss();done.run();}
            });
        }
        android.widget.ScrollView scroll=new android.widget.ScrollView(a);scroll.addView(panel);
        dialog.requestWindowFeature(android.view.Window.FEATURE_NO_TITLE);
        dialog.setContentView(scroll);
        if(first)dialog.setOnCancelListener(d->a.finish());
        dialog.getWindow().setBackgroundDrawableResource(android.R.color.transparent);
        dialog.show();
        dialog.getWindow().setLayout((int)(a.getResources().getDisplayMetrics().widthPixels*.92),-2);
    }
    static String title(JSONObject r) {
        switch(r.optString("kind")){
            case "device": return "Весь телефон";
            case "apps": case "block": return r.optString("group","Приложения");
            case "internet": return "Пауза интернета";
            case "night": return "Время сна";
            default: return "Задание";
        }
    }
    static String value(Context c,JSONObject r) {
        switch(r.optString("kind")){
            case "apps": return Budget.minutes(c,r)+" "+Strings.get(c,"мин/день");
            case "device": return r.optInt("minutes")+" "+Strings.get(c,"мин/день");
            case "block": return Strings.get(c,"Заблокированы");
            case "text": return r.optString("note");
            default: return r.optString("start")+"–"+r.optString("end");
        }
    }
}
