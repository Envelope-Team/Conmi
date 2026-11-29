package com.example.kletb

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

@Composable internal fun PersonalLimits(a:LimitActivity,permissionEpoch:Int){
    val bridge=remember(a){a.Bridge()}
    val initial=remember{JSONObject(bridge.load())}
    var dailyOn by rememberSaveable{mutableStateOf(initial.getBoolean("dailyOn"))}
    var daily by rememberSaveable{mutableIntStateOf(initial.getInt("daily"))}
    var night by rememberSaveable{mutableStateOf(initial.getBoolean("night"))}
    var from by rememberSaveable{mutableIntStateOf(initial.getInt("from"))}
    var to by rememberSaveable{mutableIntStateOf(initial.getInt("to"))}
    var appsJson by rememberSaveable{mutableStateOf(initial.getJSONObject("apps").toString())}
    val chosen=remember(appsJson){JSONObject(appsJson)}
    var picker by rememberSaveable{mutableStateOf(false)}
    var query by rememberSaveable{mutableStateOf("")}
    var result by rememberSaveable{mutableStateOf("")}
    var retry by remember{mutableIntStateOf(0)}
    var failure by remember{mutableStateOf(false)}
    var catalog by remember{mutableStateOf<List<Pair<String,String>>?>(null)}
    LaunchedEffect(retry){
        failure=false
        catalog=withContext(Dispatchers.IO){runCatching{
            val rows=Catalog.scan(a,false)
            List(rows.length()){i->rows.getJSONObject(i).let{it.getString("id") to it.getString("name")}}.sortedBy{it.second}
        }.getOrNull()}
        failure=catalog==null
    }
    val usage=remember(permissionEpoch){Budget.allowed(a)}
    val service=remember(permissionEpoch){LimitActivity.service(a)}
    val options=(15..840 step 15).toList()
    val change:(String,Int)->Unit={id,n->
        val next=JSONObject(appsJson);if(n==0)next.remove(id)else next.put(id,n);appsJson=next.toString();result=""
    }
    BackHandler(picker){picker=false}
    Layout("home",{if(it=="home")a.finish() else a.switchTab(it)}){
        if(picker)Column(Modifier.fillMaxSize().padding(16.dp)){
            TextButton(onClick={picker=false}){Text("‹  "+word("Готово"))}
            OutlinedTextField(value=query,onValueChange={query=it},label={Text(word("Поиск"))},modifier=Modifier.fillMaxWidth())
            if(failure)Action(word("Повторить")){retry++}
            else if(catalog==null)CircularProgressIndicator()
            LazyColumn{items(catalog.orEmpty().filter{it.second.contains(query,true)||it.first.contains(query,true)},key={it.first}){(id,name)->
                Row(verticalAlignment=androidx.compose.ui.Alignment.CenterVertically){
                    Checkbox(checked=chosen.optInt(id)>0,onCheckedChange={change(id,if(it)30 else 0)});Text(name)
                }
            }}
        }else Page(word("Мои лимиты")){
            Tile(Modifier.fillMaxWidth()){
                Toggle("Общий дневной лимит устройства",dailyOn){dailyOn=it}
                if(dailyOn)NumberChoice("Дневной лимит",daily,options,"мин"){daily=it}
                Toggle("Время сна",night){night=it}
                if(night){
                    NumberChoice("Начало",from,(0..23).toList(),"ч"){from=it}
                    NumberChoice("Конец",to,(0..23).toList(),"ч"){to=it}
                }
            }
            Tile(Modifier.fillMaxWidth()){
                Text(word("Лимит приложений"),style=MaterialTheme.typography.titleLarge)
                Text(word("Выберите приложения и укажите, сколько времени в день можно проводить в каждом."))
                chosen.keys().asSequence().filter{chosen.optInt(it)>0}.toList().forEach{id->
                    Text(catalog?.find{it.first==id}?.second?:id)
                    NumberChoice("Дневной лимит",chosen.getInt(id),options,"мин"){change(id,it)}
                }
                Action(word("Выбрать приложения")){picker=true}
            }
            if(!usage)Action(word("Статистика использования")){bridge.allow(true)}
            if(!service)Action(word("Служба лимитов")){bridge.allow(false)}
            if(night && from==to)Text(word("Начало и конец должны различаться"))
            Action(word("Сохранить"),!night || from!=to){
                val data=JSONObject().put("apps",chosen).put("dailyOn",dailyOn).put("daily",daily).put("night",night).put("from",from).put("to",to)
                result=if(bridge.save(data.toString()))"Настройки сохранены" else "Не удалось сохранить"
            }
            if(result.isNotEmpty())Text(word(result))
        }
    }
}