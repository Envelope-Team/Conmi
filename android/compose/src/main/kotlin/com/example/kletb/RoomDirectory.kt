package com.example.kletb

import android.content.SharedPreferences
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

@Composable internal fun RoomDirectory(a:ChatActivity,rooms:List<String>){
    val contacts=Dashboard.contacts(a)
    var revision by remember{mutableIntStateOf(0)}
    DisposableEffect(contacts){
        val listener=SharedPreferences.OnSharedPreferenceChangeListener{_,_->revision++}
        contacts.registerOnSharedPreferenceChangeListener(listener)
        onDispose{contacts.unregisterOnSharedPreferenceChangeListener(listener)}
    }
    Page(word(if(a.invitationDirectory()) "Мои коды" else "Чат")){
        if(a.invitationDirectory()){
            if(a.invitationDirectory()){
            Action(word("Создать приглашение"),Dashboard.outgoing(a).size<Dashboard.CAPACITY){a.compose()}
        }
        }
        if(rooms.isEmpty()){
            Tile(Modifier.fillMaxWidth()){
                Text(word(if(a.invitationDirectory())
                    "Здесь появятся созданные приглашения."
                    else "Пока нет собеседников"))
                if(!a.invitationDirectory()){
                    Text(
                        word("Когда участник примет приглашение, здесь появится ваша переписка."),
                        style=MaterialTheme.typography.bodyMedium
                    )
                }
            }
        }
        for(id in rooms){
            val name=remember(id,revision){a.display(id)}
            val status=remember(id,revision){when{
                contacts.getBoolean("closed."+id,false)->"Приглашение отклонено"
                contacts.getBoolean("accepted."+id,false)->"Перейти в чат"
                else->"Ожидает принятия"
            }}
            val title=remember(id,revision){contacts.getString("invitationTitle."+id,"").orEmpty()}
            val note=remember(id,revision){contacts.getString("note."+id,"").orEmpty()}
            if(a.invitationDirectory()){
                val hasCode=remember(id,revision){a.pendingInvitationCode(id).isNotEmpty()}
                var menuOpen by remember(id){mutableStateOf(false)}
                Surface(Modifier.fillMaxWidth(),shape=MaterialTheme.shapes.large,shadowElevation=1.dp){
                    Column(Modifier.padding(horizontal=12.dp,vertical=6.dp)){
                        Row(verticalAlignment=Alignment.CenterVertically){
                            Column(Modifier.weight(1f)){
                                Text(title.ifBlank { name },style=MaterialTheme.typography.titleMedium)
                                Text(word(status),style=MaterialTheme.typography.bodySmall)
                            }
                            Box{
                                IconButton(onClick={menuOpen=true}){
                                    Icon(Icons.Outlined.MoreVert,contentDescription=word("Действия"))
                                }
                                DropdownMenu(expanded=menuOpen,onDismissRequest={menuOpen=false}){
                                    if(hasCode){
                                        DropdownMenuItem(text={Text(word("Скопировать код"))},onClick={
                                            menuOpen=false
                                            a.copyInvitationCode(id)
                                        })
                                        DropdownMenuItem(text={Text(word("Поделиться"))},onClick={
                                            menuOpen=false
                                            a.shareInvitationCode(id)
                                        })
                                    }
                                    DropdownMenuItem(text={Text(word("Заметка"))},onClick={
                                        menuOpen=false
                                        a.note(id)
                                    })
                                    if(contacts.getBoolean("closed."+id,false) &&
                                       !contacts.getBoolean("accepted."+id,false)){
                                        DropdownMenuItem(text={Text(word("Удалить из списка"))},onClick={
                                            menuOpen=false
                                            a.deleteDeclinedInvitation(id)
                                        })
                                    }else if(hasCode){
                                        DropdownMenuItem(text={Text(word("Отменить приглашение"))},onClick={
                                            menuOpen=false
                                            a.revokeInvitation(id)
                                        })
                                    }
                                }
                            }
                        }
                        if(title.isNotEmpty() && status=="Перейти в чат")Text(name)
                        if(note.isNotEmpty())Text(note,style=MaterialTheme.typography.bodyMedium)
                        FilledTonalButton(onClick={a.openRoom(id)},modifier=Modifier.align(Alignment.End)){
                            Text(word("Открыть"))
                        }
                    }
                }
            }else Tile(Modifier.fillMaxWidth()){
                Text(title.ifBlank { name },style=MaterialTheme.typography.titleMedium)
                if(title.isNotEmpty() && status=="Перейти в чат")Text(name)
                Action(word(status)){a.openRoom(id)}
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