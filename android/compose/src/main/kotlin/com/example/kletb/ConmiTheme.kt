package com.example.kletb

import androidx.compose.foundation.layout.*
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp

private val ice = lightColorScheme(primary=Color(0xff2087db), onPrimary=Color.White,
    background=Color(0xffeaf5ff), surface=Color.White, onSurface=Color(0xff29445e),
    onBackground=Color(0xff29445e), surfaceTint=Color(0xff86beed),
    primaryContainer=Color(0xffdceefc), onPrimaryContainer=Color(0xff29445e),
    secondary=Color(0xff86beed), onSecondary=Color(0xff29445e),
    secondaryContainer=Color(0xffdceefc), onSecondaryContainer=Color(0xff29445e))
private val soft = lightColorScheme(primary=Color(0xffa84776), onPrimary=Color.White,
    background=Color(0xfffff5f8), surface=Color.White, onSurface=Color(0xff523c4b),
    primaryContainer=Color(0xfffbe2ed), onPrimaryContainer=Color(0xff63344b))
private val charcoal = darkColorScheme(primary=Color(0xffa9d6fa), onPrimary=Color(0xff203446),
    background=Color(0xff222932), surface=Color(0xff313c48), onSurface=Color(0xfff3f7fb),
    primaryContainer=Color(0xff415364), onPrimaryContainer=Color(0xffe4f4ff))

@Composable internal fun ConmiTheme(content: @Composable () -> Unit) {
    val ctx=LocalContext.current
    val colors=when(Appearance.current(ctx)){"host","graphite"->charcoal; "light","plum"->soft; else->ice}
    MaterialTheme(colorScheme=colors, shapes=Shapes(medium=RoundedCornerShape(16.dp),large=RoundedCornerShape(24.dp)),content=content)
}
@Composable internal fun word(key:String)=Strings.get(LocalContext.current,key)
@Composable internal fun Tile(modifier: Modifier=Modifier, content: @Composable ColumnScope.()->Unit) {
    Surface(modifier, shape=MaterialTheme.shapes.large, shadowElevation=1.dp) {
        Column(Modifier.padding(18.dp), verticalArrangement=Arrangement.spacedBy(8.dp), content=content)
    }
}
@Composable internal fun Page(title:String, body:@Composable ColumnScope.()->Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal=19.dp,vertical=16.dp),
        verticalArrangement=Arrangement.spacedBy(12.dp)) {
        Text(title,style=MaterialTheme.typography.headlineSmall)
        body()
    }
}
@Composable internal fun Navigation(tab:String, open:(String)->Unit) {
    val labels=listOf("Главная","Чат","Настройки")
    val icons=listOf(Icons.Outlined.Home, Icons.Outlined.Email, Icons.Outlined.Settings)
    Surface(Modifier.fillMaxWidth().padding(horizontal=12.dp,vertical=6.dp),shape=MaterialTheme.shapes.large,shadowElevation=2.dp) {
        Row(verticalAlignment=Alignment.CenterVertically) {
            listOf("home","chat","settings").forEachIndexed { i,id ->
                NavigationBarItem(selected=id==tab,onClick={if(id!=tab)open(id)},icon={Icon(icons[i],null)},
                    label={Text(word(labels[i]))},colors=NavigationBarItemDefaults.colors(indicatorColor=MaterialTheme.colorScheme.primaryContainer))
            }
        }
    }
}
@Composable internal fun Layout(tab:String?,open:(String)->Unit,content:@Composable ()->Unit) {
    val activity=LocalContext.current as UiActivity
    val entrance=activity.tabEntrance
    LaunchedEffect(entrance){
        if(entrance!=null)try{
            entrance.animateTo(1f,tween(durationMillis=210,easing=FastOutSlowInEasing))
        }finally{activity.endEntrance(entrance)}
    }
    Surface(Modifier.fillMaxSize(),color=MaterialTheme.colorScheme.background,contentColor=MaterialTheme.colorScheme.onSurface) {
        Column {
            Box(Modifier.weight(1f).fillMaxWidth().clipToBounds()){
                Box(Modifier.fillMaxSize().graphicsLayer {
                    val progress=entrance?.value?:1f
                    alpha=progress
                    translationY=(1f-progress)*6.dp.toPx()
                }){content()}
            }
            if(tab!=null)Navigation(tab,open)
        }
    }
}
@Composable internal fun Action(label:String,enabled:Boolean=true,onClick:()->Unit) {
    FilledTonalButton(onClick=onClick,enabled=enabled,shape=MaterialTheme.shapes.medium,modifier=Modifier.fillMaxWidth().heightIn(min=48.dp)){Text(label)}
}

@Composable internal fun Entry(title:String, icon:ImageVector, subtitle:String="", enabled:Boolean=true, onClick:()->Unit) {
    Surface(onClick=onClick,enabled=enabled,modifier=Modifier.fillMaxWidth(),shape=MaterialTheme.shapes.large,shadowElevation=1.dp) {
        Row(Modifier.heightIn(min=64.dp).padding(14.dp),horizontalArrangement=Arrangement.spacedBy(12.dp),verticalAlignment=Alignment.CenterVertically){
            Surface(shape=RoundedCornerShape(14.dp),color=MaterialTheme.colorScheme.primaryContainer){
                Icon(icon,null,Modifier.padding(9.dp).size(22.dp),tint=MaterialTheme.colorScheme.primary)
            }
            Column(Modifier.weight(1f)){
                Text(title,style=MaterialTheme.typography.titleMedium)
                if(subtitle.isNotBlank())Text(subtitle,style=MaterialTheme.typography.bodySmall)
            }
            if(enabled)Text(if(LocalLayoutDirection.current==LayoutDirection.Rtl)"‹" else "›")
        }
    }
}
