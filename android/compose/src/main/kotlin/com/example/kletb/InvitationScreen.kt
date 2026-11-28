package com.example.kletb

import android.app.TimePickerDialog
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale

@Composable internal fun Toggle(title:String,on:Boolean,enabled:Boolean=true,set:(Boolean)->Unit) {
    Row(Modifier.fillMaxWidth().heightIn(min=48.dp).clickable(enabled=enabled){set(!on)},verticalAlignment=Alignment.CenterVertically){
        Checkbox(checked=on,onCheckedChange=null,enabled=enabled);Spacer(Modifier.width(10.dp));Text(word(title))
    }
}
@Composable internal fun NumberChoice(title:String,value:Int,options:List<Int>,unit:String,set:(Int)->Unit){
    var expanded by remember { mutableStateOf(false) }
    Box{
        OutlinedButton(onClick={expanded=true}){Text("${word(title)} · $value ${word(unit)}  ▾")}
        DropdownMenu(expanded=expanded,onDismissRequest={expanded=false}){
            options.forEach{n->DropdownMenuItem(text={Text("$n ${word(unit)}")},onClick={set(n);expanded=false})}
        }
    }
}
@Composable internal fun InvitationScreen(a:ChatActivity){
    val pref=a.getSharedPreferences("taskChat",0)
    val prior = remember { runCatching { JSONObject(pref.getString("pendingSignature", "{}").orEmpty()).optJSONObject("plan") }.getOrNull() }
    val old=remember{RuleSet.items(prior)}
    var name by rememberSaveable {mutableStateOf(pref.getString("authorDraft","").orEmpty())}
    var note by rememberSaveable {mutableStateOf(pref.getString("taskDraft","").orEmpty())}
    var days by rememberSaveable {mutableIntStateOf(prior?.optInt("days",7)?:7)}
    var categories by rememberSaveable {mutableStateOf(old.any{it.optString("kind")=="apps"})}
    val groups=listOf("Мессенджеры","Соцсети","Игры","Медиа","Шопинг","Все приложения","Браузеры","Другие")
    val minuteOptions=(15..840 step 15).toList()
    var picks by rememberSaveable {mutableStateOf(IntArray(groups.size){i->old.find{it.optString("group")==groups[i]}?.optInt("minutes")?:0})}
    val device=old.find{it.optString("kind")=="device"}
    var daily by rememberSaveable {mutableStateOf(device!=null)}
    var total by rememberSaveable {mutableIntStateOf(device?.optInt("minutes")?:240)}
    val night=old.find{it.optString("kind")=="night"}
    var sleep by rememberSaveable {mutableStateOf(night!=null)}
    var from by rememberSaveable {mutableStateOf(night?.optString("start")?:"23:00")}
    var to by rememberSaveable {mutableStateOf(night?.optString("end")?:"07:00")}
    var request by rememberSaveable {mutableStateOf(old.any{it.optString("kind")=="connect"})}
    var preview by rememberSaveable {mutableStateOf(false)}
    val items=JSONArray()
    val details=mutableListOf<String>()
    if(categories)groups.forEachIndexed {i,g->if(picks[i]>0){
        items.put(JSONObject().put("kind","apps").put("group",g).put("minutes",picks[i]))
        details.add("${word(g)} · ${picks[i]} ${word("мин")}")
    }}
    if(daily){items.put(JSONObject().put("kind","device").put("minutes",total));details.add("${word("Весь телефон")} · $total ${word("мин")}")}
    if(sleep){items.put(JSONObject().put("kind","night").put("start",from).put("end",to));details.add("${word("Пауза интернета по расписанию")} · $from–$to")}
    if(request){items.put(JSONObject().put("kind","connect"));details.add(word("Запрос каталога приложений · вы решаете в чате"))}
    Page(word("Создать приглашение")){
        OutlinedTextField(value=name,onValueChange={name=it},singleLine=true,label={Text(word("Ваше имя"))},modifier=Modifier.fillMaxWidth(),isError=name.length>50)
        Tile(Modifier.fillMaxWidth()){
            Text(word("Виды ограничений"),style=MaterialTheme.typography.titleLarge)
            Toggle("Лимит категории приложений",categories){categories=it}
            if(categories)Column(Modifier.padding(start=16.dp)){
                groups.forEachIndexed{i,g->
                    Toggle(g,picks[i]>0){on->picks=picks.copyOf().also{it[i]=if(on)30 else 0}}
                    if(picks[i]>0)NumberChoice("Дневной лимит",picks[i],minuteOptions,"мин"){n->picks=picks.copyOf().also{it[i]=n}}
                }

            }
            Toggle("Общий дневной лимит устройства",daily){daily=it}
            if(daily)NumberChoice("Весь телефон",total,minuteOptions,"мин"){total=it}
            Toggle("Время сна",sleep){sleep=it}
            if(sleep){
                Text(word("Пауза интернета по расписанию"))
                listOf("Начало" to from,"Конец" to to).forEachIndexed{i,(label,value)->
                    OutlinedButton(onClick={
                        val parts=value.split(":")
                        TimePickerDialog(a,{_,h,m->val t=String.format(Locale.ROOT,"%02d:%02d",h,m);if(i==0)from=t else to=t},
                            parts[0].toInt(),parts[1].toInt(),true).show()
                    }){Text("${word(label)} · $value")}
                }
                if(from==to)Text(word("Начало и конец должны различаться"))
            }
            Toggle("Block Adult",false,false){}
            Text(word("Недоступно на Android"),style=MaterialTheme.typography.bodySmall)
            Toggle("Запросить лимит приложений",request){request=it}
        }
        NumberChoice("Срок после принятия",days,listOf(1,3,7,14,21,30),"дн."){days=it}
        OutlinedTextField(value=note,onValueChange={note=it},label={Text(word("Комментарий"))},modifier=Modifier.fillMaxWidth(),isError=note.length>500)
        val valid=name.isNotBlank() && name.length<=50 && note.length<=500 && items.length()>0 &&
            (!categories || picks.any{it>0}) && (!sleep || from!=to)
        Action(word("Посмотреть условия"),valid){preview=true}
        TextButton(onClick=a::legacyCompose){Text(word("Другие приглашения"))}
    }
    if(preview)AlertDialog(onDismissRequest={preview=false},title={Text(word("Посмотреть условия"))},
        text={Text((listOf(name)+details+listOf("$days ${word("дн.")}",note)).filter{it.isNotBlank()}.joinToString("\n"))},
        confirmButton={TextButton(onClick={
            preview=false
            val first=items.getJSONObject(0)
            val legacy=items.length()==1 && first.optString("group") !in listOf("Все приложения","Медиа","Шопинг")
            val plan=if(legacy)first else JSONObject().put("kind","bundle").put("version",1).put("items",items)
            a.createFromCompose(name.trim(),note.trim(),plan.put("days",days))
        }){Text(word("Создать код"))}},dismissButton={TextButton(onClick={preview=false}){Text(word("Назад"))}})
}