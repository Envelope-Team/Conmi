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
    val invitations=a.invitationDirectory()
    val prefs=a.getSharedPreferences("taskChat",0)
    var selected by rememberSaveable { mutableStateOf(if(invitations)prefs.getString("cmOpen","").orEmpty() else "") }
    LaunchedEffect(Unit){if(invitations)prefs.edit().remove("cmOpen").apply()}
    val visibleRooms=remember(rooms,revision){
        if(invitations)rooms else (rooms+Dashboard.outgoing(a)).distinct().filter {
            contacts.getBoolean("accepted."+it,false) && !contacts.getBoolean("closed."+it,false) && !contacts.getBoolean("ended."+it,false)
        }
    }
    Page(word(if(invitations) "Мои коды" else "Чат")){
        if(invitations && selected.isEmpty())Action(word("Создать приглашение")){a.compose()}
        EnrollmentDirectory(a,invitations,rooms.isNotEmpty(),selected){selected=it}
        if(selected.isNotEmpty())return@Page
        if(visibleRooms.isEmpty() && !invitations){
            Tile(Modifier.fillMaxWidth()){
                Text(word("Пока нет собеседников"))
                Text(word("Когда участник подтвердит условия, здесь появится ваша переписка."),
                    style=MaterialTheme.typography.bodyMedium)
            }
        }
        for(id in visibleRooms){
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
    val prefs=a.getSharedPreferences("taskChat",0)
    var selected by rememberSaveable { mutableStateOf(if(initialCode.isBlank())prefs.getString("cmPending","").orEmpty() else "") }
    var validation by remember { mutableStateOf("") }
    Page(word("Подключиться по коду")){
        if(selected.isNotEmpty()){
            GuestEnrollment(a,selected,name){selected=""}
            return@Page
        }
        val pending=prefs.getString("cmPending","").orEmpty()
        if(pending.isNotEmpty())Action(word("Моя заявка")){selected=pending}
        if(validation.isNotEmpty())Text(word(validation))
        Text(word("Введите код от управляющего, чтобы посмотреть приглашение. Вы сами решаете, принять условия или отклонить их."))
        Tile(Modifier.fillMaxWidth()){
            OutlinedTextField(value=code,onValueChange={code=it},label={Text(word("Код CM-…, CN-… или старая ссылка"))},modifier=Modifier.fillMaxWidth())
            OutlinedTextField(value=name,onValueChange={name=it},label={Text(word("Ваше имя для управляющего"))},modifier=Modifier.fillMaxWidth(),singleLine=true)
            Action(word("Посмотреть условия"),code.isNotBlank() && name.length<=50){
                val parsed=Invitation.parse(code.trim())
                when{
                    pending.isNotEmpty() && parsed!=pending -> validation="Сначала проверьте текущую заявку."
                    parsed.startsWith("CM-") && name.isBlank() -> validation="Введите имя для заявки."
                    parsed.startsWith("CM-") -> {validation="";selected=parsed}
                    else -> a.previewCode(code,name)
                }
            }
        }
        TextButton(onClick={a.switchTab("demoJoin")}){Text(word("Демо заявки на этом телефоне"))}
    }
}