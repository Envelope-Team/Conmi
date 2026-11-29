package com.example.kletb

import android.content.SharedPreferences
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier

@Composable internal fun RoomDirectory(a:ChatActivity,rooms:List<String>){
    val contacts=Dashboard.contacts(a)
    var revision by remember{mutableIntStateOf(0)}
    DisposableEffect(contacts){
        val listener=SharedPreferences.OnSharedPreferenceChangeListener{_,_->revision++}
        contacts.registerOnSharedPreferenceChangeListener(listener)
        onDispose{contacts.unregisterOnSharedPreferenceChangeListener(listener)}
    }
    Page(word(if(a.invitationDirectory()) "Другие приглашения" else "Чат")){
        Action(word("Создать приглашение"),Dashboard.outgoing(a).size<Dashboard.CAPACITY){a.compose()}
        if(rooms.isEmpty())Tile{Text(word("Здесь появятся ваши приглашения и люди, с которыми вы общаетесь."))}
        for(id in rooms){
            val name=remember(id,revision){a.display(id)}
            val status=remember(id,revision){when{
                contacts.getBoolean("closed."+id,false)->"Приглашение отклонено"
                contacts.getBoolean("accepted."+id,false)->"Перейти в чат"
                else->"Ожидает принятия"
            }}
            Tile(Modifier.fillMaxWidth()){
                val title=remember(id,revision){contacts.getString("invitationTitle."+id,"").orEmpty()}
                Text(title.ifBlank { name },style=MaterialTheme.typography.titleMedium)
                if(title.isNotEmpty() && status=="Перейти в чат")Text(name)
                Action(word(status)){a.openRoom(id)}
                val note=remember(id,revision){contacts.getString("note."+id,"").orEmpty()}
                if(note.isNotEmpty())Text(note)
                TextButton(onClick={a.note(id)}){Text(word("Заметка"))}
            }
        }
    }
}

@Composable internal fun Join(a:ChatActivity,initialCode:String,initialName:String){
    var code by rememberSaveable(initialCode){mutableStateOf(initialCode)}
    var name by rememberSaveable{mutableStateOf(initialName)}
    Page(word("Подключиться по коду")){
        Text(word("Введите код от управляющего, чтобы посмотреть приглашение. Вы сами решаете, принять условия или отклонить их."))
        Tile(Modifier.fillMaxWidth()){
            OutlinedTextField(value=code,onValueChange={code=it},label={Text(word("Код CN-… или старая ссылка"))},modifier=Modifier.fillMaxWidth())
            OutlinedTextField(value=name,onValueChange={name=it},label={Text(word("Ваше имя для автора (по желанию)"))},modifier=Modifier.fillMaxWidth(),singleLine=true)
            Action(word("Посмотреть условия"),code.isNotBlank() && name.length<=50){a.previewCode(code,name)}
        }
        TextButton(onClick={a.switchTab("demoJoin")}){Text(word("Демо заявки на этом телефоне"))}
    }
}