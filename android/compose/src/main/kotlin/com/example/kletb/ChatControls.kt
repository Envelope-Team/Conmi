package com.example.kletb

import android.text.Editable
import android.text.TextWatcher
import android.widget.TextView
import android.widget.Button
import android.widget.EditText
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp

@Composable private fun watch(v:TextView):String {
    var value by remember(v){mutableStateOf(v.text.toString())}
    DisposableEffect(v){
        val watcher=object:TextWatcher{
            override fun beforeTextChanged(s:CharSequence?,start:Int,count:Int,after:Int){}
            override fun afterTextChanged(s:Editable?){}
            override fun onTextChanged(s:CharSequence?,start:Int,before:Int,count:Int){value=s.toString()}
        }
        value=v.text.toString();v.addTextChangedListener(watcher)
        onDispose{v.removeTextChangedListener(watcher)}
    }
    return value
}
@Composable internal fun Composer(input:EditText,picker:Button,send:Button){
    val draft=watch(input)
    val picked=watch(picker)=="✓"
    var emojis by remember { mutableStateOf(false) }
    Column{
        if(emojis)Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.SpaceEvenly){
            listOf("♡","👍","😊","✨","💙").forEach{symbol->TextButton(onClick={input.append(symbol);emojis=false}){Text(symbol)}}
        }
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){
            IconButton(onClick={if(picked)picker.performLongClick() else picker.performClick()}){
                Icon(if(picked)Icons.Outlined.Clear else Icons.Outlined.Add,word(if(picked)"Удалить вложение" else "Прикрепить фото или видео"))
            }
            OutlinedTextField(value=draft,onValueChange={input.setText(it)},modifier=Modifier.weight(1f),shape=MaterialTheme.shapes.large,
                maxLines=4,placeholder={Text(word("Написать сообщение…"))},
                keyboardOptions=KeyboardOptions(imeAction=ImeAction.Send),keyboardActions=KeyboardActions(onSend={if(send.isEnabled)send.performClick()}),
                trailingIcon={IconButton(onClick={emojis=!emojis}){Text("☺")}})
            IconButton(onClick={if(send.isEnabled)send.performClick()}){Icon(Icons.Outlined.Send,word("Отправить"))}
        }
    }
}
@Composable internal fun RoomHeader(title:TextView,options:Button,back:()->Unit){
    Surface(shape=MaterialTheme.shapes.large,shadowElevation=1.dp){
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){
            IconButton(onClick=back){Icon(Icons.Outlined.ArrowBack,word("Назад"))}
            Text(watch(title),Modifier.weight(1f),style=MaterialTheme.typography.titleMedium)
            val menu=watch(options)
            if(menu.isNotBlank())IconButton(onClick={options.performClick()}){Text(menu)}
        }
    }
}