package com.example.kletb

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier

@Composable internal fun SettingsScreen(a:SettingsActivity){
    var page by rememberSaveable{mutableStateOf("Настройки")}
    val pref=a.getSharedPreferences("appearance",0)
    val home={ page="Настройки" }
    BackHandler(page!="Настройки",onBack=home)
    Layout("settings",a::openPrimaryTab) {
        key(page){if(page=="roles")Roles{ if(Dashboard.select(a,it)){
            a.startActivity(Intent.makeRestartActivityTask(android.content.ComponentName(a,MainActivity::class.java)))
        } }
        else Page(word(page)){
            if(page!="Настройки")TextButton(onClick=home){Text("‹  "+word("Назад"))}
            when(page){
                "Настройки"->{
                    val next=if(Dashboard.role(a)=="host")"participant" else "host"
                    val reason=Dashboard.restriction(a,next)
                    Entry(word("Изменить роль"),Icons.Outlined.Person,
                        if(reason.isEmpty())word(if(next=="host")"Я участник" else "Я управляю") else word(reason),reason.isEmpty()){page="roles"}
                    listOf("Оформление" to Icons.Outlined.Star,"Язык" to Icons.Outlined.List,
                        "Разрешения Android" to Icons.Outlined.Lock).forEach{(key,icon)->Entry(word(key),icon){page=key}}
                    Entry(word("Помощь"),Icons.Outlined.Info){
                            val url="https://support.pleta.workers.dev"
                            try{a.startActivity(Intent(Intent.ACTION_VIEW,Uri.parse(url)))}
                            catch(_:ActivityNotFoundException){Toast.makeText(a,url,Toast.LENGTH_LONG).show()}
                        }
                }
                "Оформление"->{
                    val names=listOf("По роли","Светлая","Мягкая","Тёмная")
                    listOf("","ice","light","graphite").forEachIndexed{i,id->
                        val selected=if(id.isEmpty())!pref.contains("theme") else pref.contains("theme") && Appearance.current(a)==id
                        Action((if(selected)"✓  " else "")+word(names[i])){
                            val editor=pref.edit()
                            if(id.isEmpty())editor.remove("theme") else editor.putString("theme",id)
                            editor.apply();a.recreate()
                        }
                    }
                }
                "Язык"->Strings.tags.forEachIndexed{i,tag->
                    Action((if(Strings.lang(a)==tag)"✓  " else "")+Strings.languages[i]){
                        pref.edit().putString("language",tag).apply();a.recreate()
                    }
                }
                "Разрешения Android"->{
                    Action(word("Статистика использования")){a.startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS))}
                    Action(word("Служба лимитов")){a.startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))}
                    Action(word("Защита настроек")){a.startActivity(Intent(a,ProtectionActivity::class.java))}
                    Action(word("Закрыть настройки по PIN")){
                        if(PinGuard.isSet(a)){AppPrefs.setLocked(a,true);a.finish()}
                        else a.startActivity(Intent(a,ProtectionActivity::class.java))
                    }
                }
            }
        }}
    }
}
