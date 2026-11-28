package com.example.kletb

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.lifecycle.Lifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

private val proposals=linkedMapOf("apps" to "Лимит категории приложений","block" to "Заблокировать приложения на время",
    "device" to "Общий дневной лимит устройства","internet" to "Пауза интернета по расписанию","text" to "Задание")

@Composable internal fun JointRules(a:RuleActivity,reply:RuleReply){
    val api=remember(a){a.Bridge()}
    val owner=api.owner()
    var data by remember{mutableStateOf(JSONObject())}
    var busy by remember{mutableStateOf(false)}
    var form by rememberSaveable{mutableStateOf("")}
    var error by remember{mutableStateOf("")}
    var sharing by rememberSaveable{mutableStateOf(false)}
    val scope=rememberCoroutineScope()
    fun request(action:String,body:JSONObject=JSONObject()){
        if(busy)return
        busy=true;error="";api.request(action,body.toString())
    }
    LaunchedEffect(reply.sequence){
        if(reply.sequence>0){
            busy=false
            if(reply.code==200){data=reply.data;form=""}
            else error=if(reply.code==409)"Задание уже изменилось. Обновите экран." else "Нет связи с сервером. Проверьте интернет и повторите."
        }
    }
    var resumed by remember{mutableStateOf(a.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED))}
    DisposableEffect(a){
        val observer=androidx.lifecycle.LifecycleEventObserver{_,_->
            resumed=a.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
        }
        a.lifecycle.addObserver(observer)
        onDispose{a.lifecycle.removeObserver(observer)}
    }
    LaunchedEffect(form,sharing,resumed){
        if(form.isEmpty() && !sharing && resumed)while(true){
            if(!busy && error.isEmpty())request("read")
            delay(10000)
        }
    }
    BackHandler(form.isNotEmpty()){form=""}
    val rule=data.optJSONObject("rule")
    val active=Dashboard.active(a,rule?:JSONObject())
    val pending=rule?.optString("state")=="pending"
    val apps=data.optJSONArray("apps")?:JSONArray()
    if(form.isNotEmpty()){
        Proposal(form,apps,busy,{form=""}){request("propose",it)}
    } else Page(word("Текущие ограничения")){
        if(rule!=null){
            Tile(Modifier.fillMaxWidth()){
                Text(word(when{active->"Условия приняты";pending->"Ожидает принятия";else->"Без активных ограничений"}))
                RuleSet.items(rule).forEach{item->
                    Text(word(Dashboard.title(item)),style=MaterialTheme.typography.titleMedium)
                    val kind=item.optString("kind")
                    if(active && !owner){
                        if(kind in listOf("device","apps","block") && !LimitActivity.service(a))
                            Text(word("Нужен доступ")+" · "+word("Служба лимитов"))
                        if(kind in listOf("device","apps") && !Budget.allowed(a))
                            Text(word("Нужен доступ")+" · "+word("Статистика использования"))
                        if(kind in listOf("night","internet") && !PauseNetwork.wanted(a))
                            Text(word("Расписание на телефоне выключено"))
                    }
                    if(kind=="apps" || kind=="block"){
                        val selected=item.optJSONArray("apps")
                        Text((0 until (selected?.length()?:0)).joinToString {selected!!.getJSONObject(it).optString("name")})
                        Text("${item.optInt("minutes")} ${word(if(kind=="block")"мин" else "мин/день")}")
                        if(active && !owner && kind=="apps"){
                            val used by produceState(-1L,reply.sequence,item.optString("id")){
                                value=withContext(Dispatchers.IO){Budget.used(a,item)}
                            }
                            if(used>=0)Text("${word("Осталось")} ${(Budget.minutes(a,item)-used/60000).coerceAtLeast(0L)} ${word("мин")}")
                        }
                    }else Text(Dashboard.value(a,item))
                }
                if(rule.optLong("until")>0)Text(DateFormat.getDateTimeInstance().format(Date(rule.getLong("until"))))
                if(rule.optInt("days")>0)Text("${word("Срок после принятия")} · ${rule.optInt("days")} ${word("дн.")}")
                if(rule.optString("note").isNotBlank() && rule.optString("kind")!="text")Text(rule.optString("note"))
            }
            if(!owner && pending){
                Action(word("Принять"),!busy){request("decide",JSONObject().put("id",rule.getString("id")).put("accept",true))}
                Action(word("Отклонить"),!busy){request("decide",JSONObject().put("id",rule.getString("id")).put("accept",false))}
            }
            if(!owner && active && RuleSet.find(rule,"night","internet").has("kind")){
                Text(word("Используется локальный VPN вместо действующего VPN телефона."))
                Action(word("Включить расписание на телефоне")){api.pause(true)}
                Action(word("Остановить расписание")){api.pause(false)}
            }
            if(!owner && active && RuleSet.find(rule,"apps","device","block").has("kind")){
                Action(word("Статистика использования")){api.permissions("usage")}
                Action(word("Служба лимитов")){api.permissions("service")}
            }
        }else if(data.length()>0)Text(word("Нет действующих правил"))
        if(owner && !active && !pending && data.length()>0){
            proposals.forEach{(kind,label)->Action(word(label),!busy){form=kind}}
        }else if(!owner){
            Action(word("Поделиться списком"),!busy){sharing=true}
            if(apps.length()>0)Action(word("Отозвать доступ"),!busy){request("catalog",JSONObject().put("apps",JSONArray()))}
        }
        Action(word("Обновить"),!busy){request("read")}
    }
    if(sharing)AlertDialog(onDismissRequest={sharing=false},title={Text(word("Мой список приложений"))},
        text={Text(word("Собеседник увидит названия доступных для выбора приложений и их категории."))},
        confirmButton={TextButton(onClick={
            sharing=false
            busy=true
            scope.launch{
                val list=withContext(Dispatchers.IO){runCatching{JSONArray(api.catalog())}.getOrNull()}
                busy=false
                if(list==null)error="Не удалось прочитать приложения." else request("catalog",JSONObject().put("apps",list))
            }
        }){Text(word("Поделиться списком"))}},dismissButton={TextButton(onClick={sharing=false}){Text(word("Отмена"))}})
    if(error.isNotEmpty())AlertDialog(onDismissRequest={error=""},text={Text(word(error))},confirmButton={TextButton(onClick={error=""}){Text("OK")}})
}

@Composable private fun Proposal(kind:String,apps:JSONArray,busy:Boolean,back:()->Unit,submit:(JSONObject)->Unit){
    var minutes by rememberSaveable(kind){mutableIntStateOf(30)}
    var days by rememberSaveable(kind){mutableIntStateOf(7)}
    var note by rememberSaveable(kind){mutableStateOf("")}
    var start by rememberSaveable(kind){mutableStateOf("23:00")}
    var end by rememberSaveable(kind){mutableStateOf("07:00")}
    var selected by rememberSaveable(kind){mutableStateOf(arrayListOf<String>())}
    val appRule=kind=="apps" || kind=="block"
    val validTime=Regex("([01][0-9]|2[0-3]):[0-5][0-9]")
    Page(word(proposals.getValue(kind))){
        TextButton(onClick=back){Text("‹  "+word("Назад"))}
        if(appRule){
            if(apps.length()==0)Text(word("Попросите собеседника поделиться списком приложений в этом чате."))
            for(i in 0 until apps.length()){
                val item=apps.getJSONObject(i);val id=item.getString("id")
                Row{Checkbox(id in selected,onCheckedChange={on->selected=ArrayList(if(on) selected+id else selected-id)});Text(item.getString("name"))}
            }
        }
        if(appRule || kind=="device")NumberChoice("Время",minutes,(15..840 step 15).toList(),"мин"){minutes=it}
        if(kind!="block")NumberChoice("Срок после принятия",days,(1..30).toList(),"дн."){days=it}
        if(kind=="internet"){
            OutlinedTextField(start,{start=it},label={Text(word("Начало"))},singleLine=true)
            OutlinedTextField(end,{end=it},label={Text(word("Конец"))},singleLine=true)
        }
        OutlinedTextField(note,{note=it},label={Text(word("Комментарий"))},modifier=Modifier.fillMaxWidth())
        val valid=(!appRule || selected.size in 1..100) && (kind!="text" || note.isNotBlank()) && note.length<=500 &&
            (kind!="internet" || start.matches(validTime) && end.matches(validTime) && start!=end)
        Action(word("Предложить задание"),valid && !busy){
            submit(JSONObject().put("kind",kind).put("days",if(kind=="block")1 else days).put("minutes",minutes)
                .put("note",note).put("start",start).put("end",end).put("ids",JSONArray(selected)))
        }
    }
}
