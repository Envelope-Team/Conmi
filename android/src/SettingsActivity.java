package com.example.kletb;

import android.annotation.SuppressLint;
import android.content.Intent;
import android.os.Bundle;
import android.widget.Toast;

import android.app.Activity;

public class SettingsActivity extends Appearance {

    @SuppressLint("MissingInflatedId")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_settings);

        android.widget.Button appearance = findViewById(R.id.appearance);
        int selected = Math.max(0, java.util.Arrays.asList(keys).indexOf(current(this)));
        appearance.setText("Оформление · " + names[selected]);
        appearance.setOnClickListener(v -> new android.app.AlertDialog.Builder(this)
            .setTitle("Оформление").setSingleChoiceItems(names,selected,(dialog,index)->{
                dialog.dismiss();
                getSharedPreferences("appearance",0).edit().putString("theme",keys[index]).apply();
                recreate();
            }).setNegativeButton("Отмена",null).show());
        findViewById(R.id.btnLimit).setOnClickListener(v -> new android.app.AlertDialog.Builder(this)
            .setTitle("Разрешения Android").setItems(new String[]{"Статистика — для учёта времени","Служба лимитов — для возврата домой"},(d,i)->
            startActivity(new Intent(i==0?android.provider.Settings.ACTION_USAGE_ACCESS_SETTINGS:android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS))).show());
        findViewById(R.id.btnProtection).setOnClickListener(v ->
                startActivity(new Intent(this, ProtectionActivity.class)));

        findViewById(R.id.btnLock).setOnClickListener(v -> {
            if (AppPrefs.getPin(this).isEmpty()) { Toast.makeText(this, "Сначала задайте PIN", Toast.LENGTH_SHORT).show(); return; } AppPrefs.setLocked(this, true);
            Toast.makeText(this, "Настройки закрыты по PIN", Toast.LENGTH_SHORT).show();
            finish();
        });

        findViewById(R.id.btnBack).setOnClickListener(v -> finish());
    }
}


