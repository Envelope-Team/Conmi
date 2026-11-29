package com.example.kletb

import android.content.Intent
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

private fun JSONArray?.objects()=List(this?.length()?:0){this!!.getJSONObject(it)}
private fun date(value:Long)=DateFormat.getDateInstance().format(Date(value))
@Composable internal fun Roles(onSelect:(String)->Unit) {
    Page("Conmi ♡") {
        Text(word("Как вы будете пользоваться Conmi?"),style=MaterialTheme.typography.headlineMedium)
        for((id,title,caption) in listOf(Triple("host","Я управляю","Предлагаю правила и управляю ограничениями"),
            Triple("participant","Я участник","Принимаю правила или устанавливаю их для себя"))) {
            Entry(word(title),if(id=="host")Icons.Outlined.Settings else Icons.Outlined.Person,word(caption)){onSelect(id)}
        }
    }
}
@Composable internal fun HomeScreen(a:MainActivity,state:JSONObject,meter:Meter) {
    val role=Dashboard.role(a)
    val bridge=remember(a){a.Actions()}
    var page by rememberSaveable(role){mutableStateOf("home")}
    var selected by rememberSaveable(role){mutableStateOf("")}
    val back:()->Boolean={if(page=="home")false else {page="home";true}}
    SideEffect { a.closeDetail=back;a.resetHome={page="home"} }
    Layout(if(role.isEmpty())null else "home",a::openPrimaryTab) {
        if(role.isEmpty())Roles { if(Dashboard.select(a,it))a.recreate() }
        else if(role=="participant")Participant(state,meter,bridge::open)
        else {
            val members=state.optJSONArray("members").objects()
            val accepted=members.filter{it.optBoolean("accepted")}
            val member=members.find{it.optString("id")==selected}
            key(page,selected){Page(when(page){"requests"->word("Заявки");"profile"->member?.optString("name")?:word("Участник");else->"Conmi ♡"}) {
                if(page!="home")TextButton(onClick={back()}){Text("‹  "+word("Назад"))}
                when(page){
                    "requests"->{
                        val pending=members.filterNot{it.optBoolean("accepted")}
                        if(pending.isEmpty())Tile{Text(word("Открытых приглашений пока нет."))}
                        pending.forEach{person->Action(person.optString("invitationTitle").ifBlank { person.optString("name") }){bridge.member(person.optString("id"),"chat")}}
                        TextButton(onClick={a.startActivity(Intent(a,DemoActivity::class.java))}){Text(word("Попробовать демо входящих заявок"))}
                    }
                    "profile"->if(member!=null){
                        val rows=member.optJSONArray("rows")
                        Tile(Modifier.fillMaxWidth()){
                            Surface(shape=CircleShape,color=MaterialTheme.colorScheme.primaryContainer,modifier=Modifier.align(Alignment.CenterHorizontally)){
                                Text(member.optString("name").take(1),Modifier.padding(20.dp),style=MaterialTheme.typography.headlineMedium)
                            }
                            Text(word(if((rows?.length()?:0)>0)"Ограничения активны" else if(member.optBoolean("known"))"Без активных ограничений" else "Сведения пока не получены"))
                            Rules(rows,Meter())
                            if(member.has("until"))Text(date(member.optLong("until")))
                        }
                        Action(word("Изменить настройки")){bridge.member(selected,"edit")}
                        Action(word("Снять все ограничения")+" · "+word("только в демо"),false){}
                        Action(word("Перейти в чат")){bridge.member(selected,"chat")}
                    }
                    else->{
                        Tile(Modifier.fillMaxWidth()){
                            Text(word("Ваши участники"));Text("${accepted.size} / ${Dashboard.CAPACITY}",style=MaterialTheme.typography.headlineLarge)
                            LinearProgressIndicator(progress={accepted.size.toFloat()/Dashboard.CAPACITY},modifier=Modifier.fillMaxWidth())
                        }
                        Row(horizontalArrangement=Arrangement.spacedBy(10.dp)){
                            Column(Modifier.weight(1f)){Action(word("Заявки")+" · "+(members.size-accepted.size)){page="requests"}}
                            Column(Modifier.weight(1f)){Action(word("Код набора"),members.size<Dashboard.CAPACITY){bridge.open("invite")}}
                        }
                        Text(word("Мои участники"),style=MaterialTheme.typography.titleLarge)
                        if(accepted.isEmpty())Tile(Modifier.fillMaxWidth()){
                            Text(word("Пока нет участников"));Text(word("Когда человек примет приглашение, здесь появится его профиль."))
                            Action(word("Создать приглашение"),members.size<Dashboard.CAPACITY){bridge.open("invite")}
                        }
                        accepted.forEach{person->Entry(person.optString("name"),Icons.Outlined.Person,
                            word(if((person.optJSONArray("rows")?.length()?:0)>0)"Ограничения активны" else "Открыть профиль")){
                            selected=person.optString("id");page="profile";bridge.member(selected,"profile")
                        }}
                    }
                }
            }}
        }
    }
}
@Composable private fun Participant(state:JSONObject,meter:Meter,open:(String)->Unit) {
    val joint=state.has("until")
    Page("Conmi ♡"){
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min),horizontalArrangement=Arrangement.spacedBy(10.dp)){
            Tile(Modifier.weight(1f).fillMaxHeight()){
                Text(word("Осталось сегодня"))
                Box(Modifier.fillMaxWidth().aspectRatio(1f),contentAlignment=Alignment.Center){
                    val fraction=if(meter.limit>0 && meter.left>=0 && meter.enabled)meter.left/(60f*meter.limit) else 0f
                    CircularProgressIndicator(progress={fraction.coerceIn(0f,1f)},modifier=Modifier.fillMaxSize(),strokeWidth=5.dp)
                    val minutes=(meter.left+59)/60
                    Text(when{meter.limit==0->"—";!meter.enabled->"∞";meter.left<0->"—";else->"%d:%02d".format(minutes/60,minutes%60)},style=MaterialTheme.typography.titleLarge)
                }
                Text(when {meter.limit==0->"…";!meter.enabled->word("Без лимита");meter.left<0->word("Нужен доступ");else->"${word("из")} ${meter.limit} ${word("мин")}"})
            }
            Tile(Modifier.weight(1f).fillMaxHeight()){
                Text(word(if(joint)"Ограничения уже получены" else "Настроить свои ограничения"),style=MaterialTheme.typography.titleMedium)
                Text(word(if(joint)"Настроены управляющим" else "Выберите время и правила"))
                Spacer(Modifier.weight(1f))
                TextButton(onClick={open(if(joint)"notifications" else "limits")}){Text(word(if(joint)"Текущие ограничения" else "Настроить"))}
            }
        }
        if(!state.optBoolean("guest"))Action(word("Ввести код приглашения")){open("join")}
        Tile(Modifier.fillMaxWidth()){
            Text(word("Активные ограничения"),style=MaterialTheme.typography.titleLarge)
            Rules(state.optJSONArray("rows"),meter)
            if(joint)Text(date(state.optLong("until")))
        }
        if(!state.optBoolean("service") || !state.optBoolean("usageAllowed"))Action(word("Разрешения Android")){open("settings")}
    }
}
@Composable private fun Rules(rows:JSONArray?,meter:Meter){
    if(rows==null || rows.length()==0){Text(word("Дополнительных ограничений нет"));return}
    for(i in 0 until rows.length()){
        val row=rows.getJSONArray(i)
        val id=row.optString(2);val limit=row.optInt(3)
        Text(if(id.isEmpty() || id.startsWith("@"))word(row.getString(0)) else row.getString(0),style=MaterialTheme.typography.titleMedium)
        if(limit>0 && meter.apps.has(id)){
            val used=meter.apps.optInt(id)
            LinearProgressIndicator(progress={(used.toFloat()/limit).coerceIn(0f,1f)},modifier=Modifier.fillMaxWidth())
            Text("${word("Использовано")} $used / $limit ${word("мин")} · ${word("Осталось")} ${(limit-used).coerceAtLeast(0)} ${word("мин")}",style=MaterialTheme.typography.bodySmall)
        } else Text(row.getString(1))
    }
}
