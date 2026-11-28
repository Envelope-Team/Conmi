package com.example.kletb;
import android.app.AlertDialog;
import android.content.Intent;
import android.os.Bundle;
import android.widget.*;

public class SettingsActivity extends Appearance {
    private boolean nativeSettings;
    private void row(int id,String text,Runnable action){
        Button b=findViewById(id);b.setText(text);b.setBackgroundTintList(null);
        b.setBackground(rounded(darkUi()?0xff343d48:0xffffffff,22));
        b.setPadding(units(18),units(12),units(18),units(12));b.setOnClickListener(v->action.run());
    }
    protected void onCreate(Bundle state){
        super.onCreate(state);nativeSettings=mountSettings(this);if(nativeSettings)return;
        setContentView(R.layout.activity_settings);
        ((TextView)findViewById(R.id.settingsTitle)).setText(tr("Настройки"));
        String[] themes={tr("По роли"),tr("Ледяная"),tr("Графитовая"),tr("Светлая")};
        int selected=getSharedPreferences("appearance",0).contains("theme")?1+java.util.Arrays.asList(keys).indexOf(current(this)):0;
        row(R.id.appearance,tr("Оформление")+" · "+themes[selected],()->new AlertDialog.Builder(this)
            .setTitle(tr("Оформление")).setSingleChoiceItems(themes,selected,(d,i)->{
                android.content.SharedPreferences.Editor edit=getSharedPreferences("appearance",0).edit();
                if(i==0)edit.remove("theme");else edit.putString("theme",keys[i-1]);edit.apply();d.dismiss();recreate();
            }).show());
        int lang=java.util.Arrays.asList(Strings.tags).indexOf(Strings.lang(this));
        row(R.id.language,tr("Язык")+" · "+Strings.languages[lang],()->new AlertDialog.Builder(this)
            .setTitle(tr("Язык")).setSingleChoiceItems(Strings.languages,lang,(d,i)->{
                getSharedPreferences("appearance",0).edit().putString("language",Strings.tags[i]).apply();d.dismiss();recreate();
            }).show());
        row(R.id.btnLimit,tr("Разрешения Android"),()->new AlertDialog.Builder(this)
            .setItems(new String[]{tr("Статистика использования"),tr("Служба лимитов"),tr("Защита настроек"),tr("Закрыть настройки по PIN")},(d,i)->{
                if(i<2)startActivity(new Intent(i==0?android.provider.Settings.ACTION_USAGE_ACCESS_SETTINGS:android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS));
                else if(i==2 || !PinGuard.isSet(this))startActivity(new Intent(this,ProtectionActivity.class));
                else {AppPrefs.setLocked(this,true);finish();}
            }).show());
        row(R.id.help,tr("Помощь"),()->{
            try{startActivity(new Intent(Intent.ACTION_VIEW,android.net.Uri.parse("https://support.pleta.workers.dev")));}
            catch(android.content.ActivityNotFoundException e){new AlertDialog.Builder(this).setMessage("https://support.pleta.workers.dev").setPositiveButton("OK",null).show();}
        });
    }
    protected void onResume(){
        super.onResume();if(nativeSettings)return;
        boolean host="host".equals(Dashboard.role(this));
        String reason=Dashboard.restriction(this,host?"participant":"host");
        row(R.id.dashboardRole,tr("Изменить роль")+" · "+tr(host?"Я управляю":"Я участник")+(reason.isEmpty()?"":"\n"+tr(reason)),()->Dashboard.choose(this,this::finish));
        findViewById(R.id.dashboardRole).setEnabled(reason.isEmpty());
    }
}