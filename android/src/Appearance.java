package com.example.kletb;
import android.app.Activity;
import android.content.Context;
import android.os.Bundle;
import android.content.Intent;
import android.view.View;
import android.widget.*;
import android.graphics.drawable.GradientDrawable;

class Appearance extends UiActivity {
    static final String[] keys = {"ice","graphite","light"};
    static final String[] names = {"Ледяная","Графитовая","Светлая"};
    static String current(Context c){
        android.content.SharedPreferences prefs=c.getSharedPreferences("appearance",0);
        String theme=prefs.getString("theme",null);
        if ("ice".equals(theme) || "light".equals(theme) || "graphite".equals(theme)) return theme;
        // Preserve the visible palette once for installations that followed the role.
        String selected="plum".equals(theme) ? "light"
            : "host".equals(theme) || "host".equals(Dashboard.role(c)) ? "graphite" : "ice";
        prefs.edit().putString("theme",selected).apply();
        return selected;
    }
    String tr(String key){return Strings.get(this,key);}
    @Override protected void attachBaseContext(Context base){
        android.content.res.Configuration cfg=new android.content.res.Configuration(base.getResources().getConfiguration());
        java.util.Locale locale=java.util.Locale.forLanguageTag(Strings.lang(base));
        cfg.setLocale(locale);cfg.setLayoutDirection(locale);
        super.attachBaseContext(base.createConfigurationContext(cfg));
    }
    private String appliedLang;
    private String applied;
    protected void onCreate(Bundle state) {
        applied = current(this);appliedLang=Strings.lang(this);
        setTheme("host".equals(applied) ? R.style.Host : "graphite".equals(applied) ? R.style.Graphite : "light".equals(applied) ? R.style.Plum : R.style.Ice);
        super.onCreate(state);
    }
    int units(int value){return Math.round(value*getResources().getDisplayMetrics().density);}
    boolean darkUi(){return "host".equals(current(this)) || "graphite".equals(current(this));}
    GradientDrawable rounded(int color,int radius){
        GradientDrawable shape=new GradientDrawable();shape.setColor(color);shape.setCornerRadius(units(radius));return shape;
    }
    void switchTab(String tab){
        startActivity(new Intent(this,MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP|Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra("tab",tab));
    }
    @Override public void setContentView(int layout){
        setContentView(getLayoutInflater().inflate(layout,null));
    }
    @Override public void setContentView(View content){
        if(this instanceof MainActivity){super.setContentView(content);return;}
        String currentTab=this instanceof ChatActivity || this instanceof RuleActivity?"chat":"settings";
        View frame=sectionFrame(content,currentTab);
        if(frame!=null){super.setContentView(frame);return;}
        boolean dark=darkUi(), plum="light".equals(current(this));
        int bg=dark?0xff252c35:plum?0xfffff7fa:0xffeaf4fc;
        int card=dark?0xff343d48:plum?0xfffffaf6:0xffffffff;
        int accent=dark?0xffc2e3fa:plum?0xffa94171:0xff086dcb;
        LinearLayout root=new LinearLayout(this);root.setOrientation(1);root.setBackgroundColor(bg);
        root.addView(content,new LinearLayout.LayoutParams(-1,0,1));
        LinearLayout bar=new LinearLayout(this);bar.setPadding(units(5),units(4),units(5),units(4));bar.setBackground(rounded(card,18));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.setMargins(units(12),units(4),units(12),units(8));root.addView(bar,lp);
        String active=this instanceof ChatActivity || this instanceof RuleActivity?"chat":"settings";
        String[] tabs={"home","chat","settings"},labels={"Главная","Чат","Настройки"},icons={"⌂","◌","⚙"};
        for(int i=0;i<tabs.length;i++){
            String tab=tabs[i];boolean selected=active.equals(tab);
            Button b=new Button(this);b.setAllCaps(false);b.setTextSize(13);b.setMinWidth(0);b.setMinimumWidth(0);
            b.setPadding(0,units(4),0,units(4));b.setText(icons[i]+"\n"+tr(labels[i]));b.setContentDescription(tr(labels[i]));
            b.setTextColor(selected?accent:dark?0xffe4dbe7:0xff465872);b.setSelected(selected);
            b.setBackground(rounded(selected?(dark?0xff455463:plum?0xffefe3ec:0xffdeedfb):card,14));
            b.setOnClickListener(v->switchTab(tab));bar.addView(b,new LinearLayout.LayoutParams(0,-2,1));
        }
        super.setContentView(root);
    }
    protected void onResume() {
        super.onResume();
        if (!current(this).equals(applied) || !Strings.lang(this).equals(appliedLang)) recreate();
    }
}
