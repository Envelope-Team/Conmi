package com.example.kletb

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.*
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.json.JSONObject
import kotlinx.coroutines.flow.collect

@Composable internal fun MessageHistory(feed:MessageFeed, open:(JSONObject)->Unit){
    val scroll=rememberLazyListState()
    var follow by remember { mutableStateOf(true) }
    LaunchedEffect(scroll){ snapshotFlow { scroll.isScrollInProgress to scroll.canScrollForward }.collect { (moving,more)->if(moving || !more)follow=!more } }
    val size=feed.items.length()
    LaunchedEffect(size){if(follow && size>0)scroll.scrollToItem(size-1)}
    LazyColumn(Modifier.fillMaxSize(), state=scroll,contentPadding=PaddingValues(vertical=8.dp),verticalArrangement=Arrangement.spacedBy(8.dp)){
        if(size==0)item{Text(word("Пока нет сообщений"),Modifier.padding(12.dp))}
        items(size){i->
            val item=feed.items.getJSONObject(i)
            val own=item.optBoolean("owner")==feed.host
            BoxWithConstraints(Modifier.fillMaxWidth(),contentAlignment=if(own)Alignment.CenterEnd else Alignment.CenterStart){
                Surface(Modifier.widthIn(max=maxWidth*.78f),shape=MaterialTheme.shapes.medium,
                    color=if(own)MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface){
                    Column(Modifier.padding(horizontal=14.dp,vertical=10.dp)){
                        if(item.optString("text").isNotEmpty())SelectionContainer{Text(item.optString("text"))}
                        item.optJSONObject("attachment")?.let{file->TextButton(onClick={open(file)}){
                            Text(word(if(file.optString("mime").startsWith("video"))"Открыть видео" else "Открыть фото"))
                        }}
                    }
                }
            }
        }
    }
}
