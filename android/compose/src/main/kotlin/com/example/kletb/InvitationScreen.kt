package com.example.kletb

import android.app.TimePickerDialog
import android.content.Intent
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.outlined.*
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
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
@Composable private fun InviteChoice(label:String,value:String,options:List<String>,select:(String)->Unit){
    var expanded by remember {mutableStateOf(false)}
    Box {
        OutlinedButton(onClick={expanded=true}){Text(word(label)+" · "+word(value)+"  ▾")}
        DropdownMenu(expanded,onDismissRequest={expanded=false}){
            options.forEach { option ->
                DropdownMenuItem(text={Text(word(option))},onClick={select(option);expanded=false})
            }
        }
    }
}


@Composable
private fun FieldCard(label: String, value: String, hint: String, icon: ImageVector,
                      invalid: Boolean = false, change: (String) -> Unit) {
    Surface(modifier = Modifier.fillMaxWidth(), shape = androidx.compose.foundation.shape.RoundedCornerShape(22.dp)) {
        Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Box(Modifier.width(32.dp), contentAlignment = Alignment.Center) { Icon(icon, null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(24.dp)) }
            Column(Modifier.weight(1f)) {
                OutlinedTextField(value, change, Modifier.fillMaxWidth(), singleLine = true,
                    label = { Text(word(label)) }, isError = invalid, shape = androidx.compose.foundation.shape.RoundedCornerShape(16.dp))
                Text(word(hint), Modifier.padding(top = 5.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun RuleCard(title: String, hint: String, icon: ImageVector, checked: Boolean,
                     enabled: Boolean = true, useSwitch: Boolean = false, change: (Boolean) -> Unit,
                     settings: @Composable ColumnScope.() -> Unit = {}) {
    Surface(modifier = Modifier.fillMaxWidth(), shape = androidx.compose.foundation.shape.RoundedCornerShape(22.dp)) {
        Column(Modifier.fillMaxWidth()) {
            Row(Modifier.fillMaxWidth().toggleable(value = checked, enabled = enabled,
                role = if (useSwitch) Role.Switch else Role.Checkbox, onValueChange = change)
                .heightIn(min = 88.dp).padding(horizontal = 16.dp, vertical = 12.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.width(32.dp), contentAlignment = Alignment.Center) { Icon(icon, null, tint = if (enabled) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline, modifier = Modifier.size(24.dp)) }
                Column(Modifier.weight(1f)) {
                    Text(word(title), style = MaterialTheme.typography.titleSmall)
                    if (hint.isNotEmpty()) Text(word(hint), style = MaterialTheme.typography.bodySmall)
                }
                if (useSwitch) Switch(checked, onCheckedChange = null, enabled = enabled)
                else Checkbox(checked, onCheckedChange = null, enabled = enabled)
            }
            if (checked) Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 16.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp), content = settings)
        }
    }
}

// Use the single-rule format wherever older recipients support it.
private fun invitationPlan(items: JSONArray, hasMessage: Boolean, days: Int): JSONObject? {
    val first = items.optJSONObject(0)
    val plan = when {
        first == null -> if (hasMessage) JSONObject().put("kind", "text") else return null
        items.length() == 1 && first.optString("group") !in listOf("Все приложения", "Медиа", "Шопинг") -> first
        else -> JSONObject().put("kind", "bundle").put("version", 1).put("items", items)
    }
    return plan.put("days", if (plan.optString("kind") == "block") 1 else days)
}

@Composable internal fun InvitationScreen(a:ChatActivity){
    val pref=a.getSharedPreferences("taskChat",0)
    val draft=remember { Dashboard.`object`(pref.getString("cmDraft",pref.getString("pendingSignature","{}"))) }
    val prior=draft.optJSONObject("plan")
    var title by rememberSaveable {mutableStateOf(draft.optString("title",pref.getString("invitationTitleDraft","").orEmpty()))}
    var block by rememberSaveable { mutableStateOf(prior?.optString("kind") == "block") }
    val classicGroups=listOf("Мессенджеры","Соцсети","Видео","Игры","Браузеры","Другие")
    var blockGroup by rememberSaveable {mutableStateOf(prior?.optString("group")?.takeIf { it in classicGroups } ?: classicGroups.first())}
    var blockMinutes by rememberSaveable {mutableIntStateOf(prior?.optInt("minutes",30)?:30)}
    var attachment by rememberSaveable {mutableStateOf(if (draft.has("plan")) draft.optString("localFile") else pref.getString("createFile","").orEmpty())}
    val picker=rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()){uri->
        if(uri!=null){
            try { a.contentResolver.takePersistableUriPermission(uri,Intent.FLAG_GRANT_READ_URI_PERMISSION) }
            catch (_:SecurityException) { /* The current read grant can still be used. */ }
            attachment=uri.toString()
        }
    }
    val old=remember{RuleSet.items(prior)}
    var name by rememberSaveable {mutableStateOf(draft.optString("author",pref.getString("authorDraft","").orEmpty()))}
    var note by rememberSaveable {mutableStateOf(draft.optString("text",pref.getString("taskDraft","").orEmpty()))}
    var attachMessage by rememberSaveable { mutableStateOf(note.isNotBlank() || attachment.isNotEmpty() || prior?.optString("kind") == "text") }
    var days by rememberSaveable {mutableIntStateOf(prior?.optInt("days",7)?:7)}
    var categories by rememberSaveable {mutableStateOf(old.any{it.optString("kind")=="apps"})}
    val groups=listOf("Мессенджеры","Соцсети","Игры","Видео","Медиа","Шопинг","Все приложения","Браузеры","Другие")
    val minuteOptions=(15..840 step 15).toList()
    var picks by rememberSaveable {mutableStateOf(IntArray(groups.size){i->old.find{it.optString("kind")=="apps" && it.optString("group")==groups[i]}?.optInt("minutes")?:0})}
    val device=old.find{it.optString("kind")=="device"}
    var daily by rememberSaveable {mutableStateOf(device!=null)}
    var total by rememberSaveable {mutableIntStateOf(device?.optInt("minutes")?:240)}
    val night=old.find{it.optString("kind") in listOf("night","internet")}
    var sleep by rememberSaveable {mutableStateOf(night!=null)}
    var from by rememberSaveable {mutableStateOf(night?.optString("start")?:"23:00")}
    var to by rememberSaveable {mutableStateOf(night?.optString("end")?:"07:00")}
    var request by rememberSaveable {mutableStateOf(old.any{it.optString("kind")=="connect"})}
    var preview by rememberSaveable {mutableStateOf(false)}

    val items = JSONArray()
    val details = mutableListOf<String>()
    if (categories) groups.forEachIndexed { i, group ->
        if (picks[i] > 0) {
            items.put(JSONObject().put("kind","apps").put("group",group).put("minutes",picks[i]))
            details.add("${word(group)} · ${picks[i]} ${word("мин")}")
        }
    }
    if (daily) {
        items.put(JSONObject().put("kind","device").put("minutes",total))
        details.add("${word("Весь телефон")} · $total ${word("мин")}")
    }
    if (sleep) {
        items.put(JSONObject().put("kind","night").put("start",from).put("end",to))
        details.add("${word("Пауза интернета по расписанию")} · $from–$to")
    }
    if (request) {
        items.put(JSONObject().put("kind","connect"))
        details.add(word("Запрос каталога приложений · вы решаете в чате"))
    }
    if (block) {
        items.put(JSONObject().put("kind","block").put("group",blockGroup).put("minutes",blockMinutes))
        details.add("${word("Заблокировать категорию на время")} · ${word(blockGroup)} · $blockMinutes ${word("мин")}")
    }
    val message = if (attachMessage) note.trim() else ""
    val file = if (attachMessage) attachment else ""
    if (file.isNotEmpty()) details.add(word("Вложение выбрано"))
    val plan = invitationPlan(items, message.isNotEmpty() || file.isNotEmpty(), days)
    val otherRules = categories || daily || sleep || request
    val videoInBundle = categories && picks[groups.indexOf("Видео")] > 0 && items.length() > 1
    val valid = (file.isNotEmpty() || (title.isNotBlank() && title.trim().length <= 50)) && plan != null && name.isNotBlank() && name.length <= 50 &&
        (!attachMessage || note.length <= 500) && (!categories || picks.any { it > 0 }) &&
        (!sleep || from != to) && !(block && otherRules) && !videoInBundle
    val create = {
        if (valid) a.createFromCompose(title.trim(),name.trim(),message,plan,file)
    }

    // Layout reserves the bottom navigation. ChatActivity uses adjustResize for the IME.
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val compactFooter = maxHeight < 300.dp
        Column(Modifier.fillMaxSize().padding(horizontal = 14.dp)) {
            Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState())
                .padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = a::onBackPressed) {
                        Icon(Icons.AutoMirrored.Outlined.ArrowBack, word("Назад"))
                    }
                    Text(word("Создать приглашение"), style = MaterialTheme.typography.titleLarge)
                }
                FieldCard("Название приглашения", title, "Видно только вам · до 50 символов", Icons.Outlined.Edit) { title = it }
                FieldCard("Ваше имя", name, "Это имя увидит получатель.", Icons.Outlined.Person, name.length > 50) { name = it }
                RuleCard("Лимит категории приложений", "Дневной лимит для каждой выбранной категории.",
                    Icons.AutoMirrored.Outlined.List, categories, enabled = !block, change = { categories = it }) {
                    groups.forEachIndexed { i, group ->
                        Toggle(group,picks[i] > 0) { on -> picks = picks.copyOf().also { it[i] = if (on) 30 else 0 } }
                        if (picks[i] > 0) NumberChoice("Дневной лимит",picks[i],minuteOptions,"мин") { n ->
                            picks = picks.copyOf().also { it[i] = n }
                        }
                    }
                    if (videoInBundle) Text(word("Для набора условий выберите «Медиа» вместо «Видео»."))
                }
                RuleCard("Общий дневной лимит устройства", "Общее время на телефоне за день.",
                    Icons.Outlined.Phone, daily, enabled = !block, change = { daily = it }) {
                    NumberChoice("Весь телефон",total,minuteOptions,"мин") { total = it }
                }
                RuleCard("Время сна", "Пауза интернета по расписанию", Icons.Outlined.DateRange,
                    sleep, enabled = !block, change = { sleep = it }) {
                    listOf("Начало" to from, "Конец" to to).forEachIndexed { i, (label,value) ->
                        OutlinedButton(onClick = {
                            val parts = value.split(":")
                            TimePickerDialog(a,{ _,h,m ->
                                val time = String.format(Locale.ROOT,"%02d:%02d",h,m)
                                if (i == 0) from = time else to = time
                            },parts[0].toInt(),parts[1].toInt(),true).show()
                        }) { Text("${word(label)} · $value") }
                    }
                    if (from == to) Text(word("Начало и конец должны различаться"))
                }
                RuleCard("Заблокировать категорию на время", "Только как отдельное ограничение.",
                    Icons.Outlined.Lock, block, enabled = !otherRules, change = { block = it }) {
                    InviteChoice("Категория",blockGroup,classicGroups) { blockGroup = it }
                    NumberChoice("На сколько закрыть приложения",blockMinutes,minuteOptions,"мин") { blockMinutes = it }
                }
                RuleCard("Запросить лимит приложений", "Запрос каталога приложений · вы решаете в чате",
                    Icons.Outlined.Share, request, enabled = !block, change = { request = it })
                RuleCard("Block Adult", "Пока недоступно на Android", Icons.Outlined.Lock,
                    false, enabled = false, change = {})
                RuleCard("Прикрепить сообщение", "", Icons.Outlined.MailOutline, attachMessage,
                    useSwitch = true, change = { attachMessage = it }) {
                    OutlinedTextField(note,{ note = it },Modifier.fillMaxWidth(),
                        label = { Text(word("Вступительное сообщение")) }, minLines = 2, maxLines = 4,
                        isError = note.length > 500, supportingText = { Text("${note.length} / 500") })
                    TextButton(onClick = { picker.launch(arrayOf("image/jpeg","image/png","image/webp","video/mp4")) }) {
                        Text(word(if (attachment.isEmpty()) "Прикрепить фото / видео" else "Вложение выбрано"))
                    }
                    Text(word("С вложением будет создан одноразовый код CN. Без вложения — постоянный код CM."))
                    if (attachment.isNotEmpty()) TextButton(onClick = { attachment = "" }) { Text(word("Убрать вложение")) }
                }
                if (block) Text(word("Срок после принятия") + " · " + blockMinutes + " " + word("мин"), Modifier.padding(8.dp))
                else NumberChoice("Срок после принятия",days,(1..30).toList(),"дн.") { days = it }
                if (plan == null && !otherRules) Text(word("Выберите ограничение или прикрепите сообщение."), style = MaterialTheme.typography.bodySmall)
                TextButton(onClick = a::showInvitations) { Text(word("Другие приглашения")) }
            }
            val previewButton: @Composable (Modifier) -> Unit = { modifier ->
                FilledTonalButton(onClick = { preview = true }, enabled = valid, modifier = modifier) {
                    Text(word("Посмотреть условия"))
                }
            }
            val createButton: @Composable (Modifier) -> Unit = { modifier ->
                Button(onClick = create, enabled = valid, modifier = modifier) { Text(word("Создать приглашение")) }
            }
            if (compactFooter) Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                previewButton(Modifier.weight(1f))
                createButton(Modifier.weight(1f))
            } else Column(Modifier.fillMaxWidth().padding(vertical = 3.dp)) {
                previewButton(Modifier.fillMaxWidth())
                createButton(Modifier.fillMaxWidth())
            }
        }
    }
    if (preview) AlertDialog(onDismissRequest = { preview = false }, title = { Text(word("Посмотреть условия")) },
        text = { Text((listOf(title,name) + details + listOfNotNull(if (block) null else "$days ${word("дн.")}",message))
            .filter { it.isNotBlank() }.joinToString("\n"),Modifier.verticalScroll(rememberScrollState())) },
        confirmButton = { TextButton(enabled = valid,onClick = { preview = false; create() }) { Text(word("Создать приглашение")) } },
        dismissButton = { TextButton(onClick = { preview = false }) { Text(word("Назад")) } })
}
