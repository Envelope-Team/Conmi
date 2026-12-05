package com.example.kletb

import android.content.Context
import androidx.activity.compose.BackHandler
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

private fun ChatActivity.chatPrefs() = getSharedPreferences("taskChat", Context.MODE_PRIVATE)
private fun JSONArray?.rows() = (0 until (this?.length() ?: 0)).mapNotNull { this?.optJSONObject(it) }
private fun payload(vararg fields: Pair<String,String>) = JSONObject().apply { fields.forEach { put(it.first,it.second) } }

private class EnrollmentError(val status:Int, reason:String) : IOException(when {
    reason=="capacity" -> "Все места заняты. Заявка осталась в очереди."
    status==410 -> "Код отключён управляющим."
    status==403 -> "Нет доступа к этому приглашению."
    status==404 -> "Код или заявка не найдены. Проверьте код и версию сервера."
    status==409 -> "Статус изменился. Обновите список."
    status==429 -> "Слишком много запросов. Попробуйте позже."
    else -> "Не удалось выполнить запрос. Попробуйте ещё раз."
})

private suspend fun ChatActivity.enroll(action:String, body:JSONObject=JSONObject()):JSONObject = withContext(Dispatchers.IO){
    val prefs=chatPrefs()
    val connection=URL(prefs.getString("base","https://api.pleta.org")+"/enrollment/"+action).openConnection() as HttpURLConnection
    try {
        connection.instanceFollowRedirects=false
        connection.connectTimeout=10000
        connection.readTimeout=10000
        connection.requestMethod="POST"
        connection.doOutput=true
        connection.setRequestProperty("Authorization","Bearer "+prefs.getString("token",""))
        connection.setRequestProperty("Content-Type","application/json")
        connection.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
        val status=connection.responseCode
        if(status!=200){
            val error=connection.errorStream?.bufferedReader()?.use { it.readText() }.orEmpty()
            throw EnrollmentError(status,runCatching { JSONObject(error).optString("error") }.getOrDefault(""))
        }
        connection.inputStream.bufferedReader(Charsets.UTF_8).use { JSONObject(it.readText()) }
    } finally { connection.disconnect() }
}

private fun Throwable.forUser() = if(this is EnrollmentError) message.orEmpty() else "Нет связи с сервером. Повторите запрос."

private fun ChatActivity.rememberMembers(code:String,detail:JSONObject){
    val contacts=Dashboard.contacts(this)
    val edit=contacts.edit()
    val active=mutableSetOf<String>()
    for(row in detail.getJSONArray("applications").rows()){
        val id=row.optString("room")
        if(row.optString("state")!="active" || id.isBlank() || contacts.getBoolean("ended."+id,false))continue
        active.add(id)
        edit.putString("cmSource."+id,code).putBoolean("closed."+id,false)
        // The legacy contact store distinguishes outgoing rooms by a nonempty role marker.
        edit.putString("invite."+id,"host").putBoolean("cmRoom."+id,true)
            .putBoolean("accepted."+id,true).putString("name."+id,row.optString("name"))
    }
    for((key,source) in contacts.all){
        if(key.startsWith("cmSource.") && source==code){
            val id=key.removePrefix("cmSource.")
            if(id !in active)edit.putBoolean("closed."+id,true)
        }
    }
    edit.apply()
}

@Composable internal fun EnrollmentDirectory(a:ChatActivity, invitations:Boolean, hasLegacy:Boolean, selected:String, select:(String)->Unit){
    var loaded by remember { mutableStateOf(false) }
    var notice by remember(selected) { mutableStateOf("") }
    var codes by remember { mutableStateOf(emptyList<JSONObject>()) }
    var detail by remember(selected) { mutableStateOf<JSONObject?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    var operation by remember(selected) { mutableStateOf<Pair<String,String>?>(null) }
    var error by remember(selected) { mutableStateOf("") }
    var busy by remember(selected) { mutableStateOf(false) }
    var disableDialog by rememberSaveable(selected) { mutableStateOf(false) }
    BackHandler(enabled=selected.isNotEmpty()){select("")}
    LaunchedEffect(selected,refresh,operation){
        val mutation=operation
        busy=true
        error=""
        try {
            if(selected.isEmpty()){
                codes=a.enroll("list").getJSONArray("codes").rows()
                loaded=true
                if(!invitations)for(code in codes){
                    val value=code.getString("code")
                    a.rememberMembers(value,a.enroll("detail",payload("code" to value)))
                }
            }else{
                val body=payload("code" to selected)
                if(mutation!=null){
                    body.put("application",mutation.second)
                    a.enroll(mutation.first,body)
                    notice=when(mutation.first){
                        "approve"->"Заявка одобрена. Участнику осталось подтвердить условия."
                        "reject"->"Заявка отклонена."
                        else->"Код отключён. Существующие чаты доступны."
                    }
                }
                val result=a.enroll("detail",body)
                a.rememberMembers(selected,result)
                detail=result
            }
        } catch(e:CancellationException){throw e}
        catch(e:Exception){error=e.forUser()}
        finally { busy=false }
    }
    // A second tap retries even when the previous operation had the same arguments.
    fun run(action:String,id:String=""){notice="";operation=action to id;refresh++}
    if(selected.isNotEmpty()){
        TextButton(onClick={select("")}){Text(word("Назад"))}
        Text(detail?.optString("title").orEmpty(),style=MaterialTheme.typography.titleLarge)
        Text(selected)
        detail?.let { d->
            if(d.optBoolean("enabled")){
                TextButton(onClick={a.copyCode(selected)}){Text(word("Скопировать код"))}
                TextButton(onClick={a.shareCode(selected)}){Text(word("Поделиться"))}
                TextButton(enabled=!busy,onClick={disableDialog=true}){Text(word("Отключить код"))}
            }else Text(word("Код отключён"))
            val rows=d.optJSONArray("applications").rows()
            listOf("pending" to "Очередь заявок","approved" to "Ожидают подтверждения","active" to "Активные участники",
                "rejected" to "Отклонённые заявки","archived" to "Архив").forEach { (state,title)->
                val group=rows.filter { it.optString("state")==state }
                if(group.isNotEmpty() || state=="pending" || state=="active"){
                    Text(word(title)+" · "+group.size,style=MaterialTheme.typography.titleMedium)
                    if(group.isEmpty())Text(word(if(state=="pending")"Новых заявок пока нет." else "Здесь появятся участники после подтверждения условий."))
                    group.forEach { row->Tile {
                        Text(row.optString("name"))
                        if(state=="pending")Action(word("Принять"),!busy){run("approve",row.getString("id"))}
                        if(state=="pending" || state=="approved")TextButton(enabled=!busy,onClick={run("reject",row.getString("id"))}){Text(word("Отклонить"))}
                        if(state=="active" && !Dashboard.contacts(a).getBoolean("ended."+row.optString("room"),false))
                            Action(word("Перейти в чат")){a.chatPrefs().edit().putString("cmOpen",selected).apply();a.openRoom(row.getString("room"))}
                    }}
                }
            }
        }
        if(disableDialog)AlertDialog(onDismissRequest={disableDialog=false},title={Text(word("Отключить код?"))},
            text={Text(word("Новые заявки закроются. Текущие заявки и чаты сохранятся."))},
            confirmButton={TextButton(onClick={disableDialog=false;run("disable")}){Text(word("Отключить"))}},
            dismissButton={TextButton(onClick={disableDialog=false}){Text(word("Отмена"))}})
    }else if(invitations){
        if(loaded && codes.isEmpty() && !hasLegacy)Text(word("Пока нет кодов. Создайте приглашение, чтобы принимать заявки."))
        codes.forEach { row->Tile {
            Text(row.optString("title"),style=MaterialTheme.typography.titleMedium)
            val enabled=row.optInt("enabled")==1
            Text(word(if(enabled)"Приём заявок открыт" else "Код отключён"),
                color=if(enabled) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
            Action(word("Открыть")){select(row.getString("code"))}
        }}
    }
    if(notice.isNotEmpty())Text(word(notice))
    if(error.isNotEmpty())Text(word(error))
    TextButton(enabled=!busy,onClick={operation=null;refresh++}){Text(word(if(busy)"Загрузка…" else "Обновить список"))}
}

private fun termsText(response:JSONObject):String = buildString {
    appendLine(response.optString("author"))
    appendLine(response.optString("text"))
    val plan=response.getJSONObject("plan")
    val items=if(plan.optString("kind")=="bundle")plan.optJSONArray("items").rows() else listOf(plan)
    for(item in items)appendLine(when(item.getString("kind")){
        "apps" -> item.optString("group")+" · "+item.optInt("minutes")+" мин/день"
        "block" -> "Блокировка · "+item.optString("group")+" · "+item.optInt("minutes")+" мин"
        "device" -> "Весь телефон · "+item.optInt("minutes")+" мин/день"
        "internet","night" -> "Пауза интернета · "+item.optString("start")+"–"+item.optString("end")
        "connect" -> "Запрос каталога приложений · по вашему согласию"
        "text" -> "Текстовое задание"
        else -> throw IOException("plan")
    })
    if(plan.optString("kind")!="block")append("Срок после принятия · "+plan.optInt("days")+" дн.")
}

@Composable internal fun GuestEnrollment(a:ChatActivity,code:String,name:String,back:()->Unit){
    val prefs=a.chatPrefs()
    var result by remember(code){mutableStateOf<JSONObject?>(null)}
    var error by remember(code){mutableStateOf("")}
    var request by remember(code){mutableStateOf("load")}
    var revision by remember(code){mutableIntStateOf(0)}
    var busy by remember(code){mutableStateOf(false)}
    var hideDialog by rememberSaveable(code){mutableStateOf(false)}
    val state=result?.optString("state").orEmpty()
    fun fetch(action:String){request=action;revision++}
    LaunchedEffect(code,revision){
        busy=true;error=""
        val body=payload("code" to code)
        try{
            result=when(request){
                "apply"->{
                    // Record the code before sending so a lost response can be recovered with status.
                    prefs.edit().putString("cmPending",code).putString("myGuestName",name.trim()).apply()
                    a.enroll("apply",body.put("name",name.trim()))
                }
                else->try{a.enroll("status",body)}catch(e:EnrollmentError){
                    if(e.status!=404)throw e
                    a.enroll("resolve",body)
                }
            }
        }catch(e:CancellationException){throw e}
        catch(e:Exception){
            error=e.forUser()
            if(e is EnrollmentError && e.status in listOf(403,404,410) && prefs.getString("cmPending","")==code)
                prefs.edit().remove("cmPending").apply()
        }
        finally{busy=false}
    }
    LaunchedEffect(code,state,revision){
        while(state=="pending" || state=="approved"){
            delay(15000)
            if(a.hasWindowFocus() && !busy){fetch("load");break}
        }
    }
    fun leave(){
        if(!busy && (state in listOf("rejected","archived") || (result!=null && state.isEmpty() && error.isEmpty()))){
            if(prefs.getString("cmPending","")==code)prefs.edit().remove("cmPending").apply()
        }
        back()
    }
    BackHandler { leave() }
    TextButton(onClick={leave()}){Text(word("Назад"))}
    Text(code)
    result?.let { r->
        val terms=remember(r){runCatching { termsText(r) }.getOrNull()}
        Tile { Text(word("Условия приглашения"),style=MaterialTheme.typography.titleMedium);Text(terms ?: word("Обновите приложение, чтобы прочитать условия.")) }
        when(state){
            ""->Action(word("Отправить заявку"),!busy && terms!=null && name.isNotBlank()){fetch("apply")}
            "pending"->Text(word("Заявка в очереди. Ждём решения управляющего."))
            "approved"->{
                Text(word("Заявка одобрена. Проверьте условия перед принятием."))
                Action(word("Подтвердить условия"),!busy && terms!=null){
                    prefs.edit().putString("cmPending",code).apply()
                    a.confirmEnrollment(code,r)
                }
            }
            "active"->Action(word("Открыть чат")){a.enterEnrollmentRoom(r.getString("room"),r.optString("author"))}
            "rejected"->Text(word("Заявка отклонена"))
            "archived"->{
                Text(word("Переписка завершена"))
                Action(word("Подать заявку повторно"),!busy && terms!=null && name.isNotBlank()){fetch("apply")}
            }
        }
    }
    if(state in listOf("pending","approved")){
        TextButton(enabled=!busy,onClick={hideDialog=true}){Text(word("Ввести другой код"))}
        if(hideDialog)AlertDialog(onDismissRequest={hideDialog=false},title={Text(word("Ввести другой код?"))},
            text={Text(word("Заявка останется у управляющего. Вы сможете вернуться к ней по этому коду."))},
            confirmButton={TextButton(onClick={
                prefs.edit().remove("cmPending").apply()
                hideDialog=false
                back()
            }){Text(word("Продолжить"))}},dismissButton={TextButton(onClick={hideDialog=false}){Text(word("Отмена"))}})
    }
    if(error.isNotEmpty())Text(word(error))
    TextButton(enabled=!busy,onClick={fetch("load")}){Text(word(if(busy)"Загрузка…" else "Обновить статус"))}
}
