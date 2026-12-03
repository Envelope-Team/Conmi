package com.example.kletb

import android.view.View
import android.content.Intent
import android.os.Bundle
import android.provider.Settings
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.activity.ComponentActivity
import androidx.compose.runtime.*
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ComposeView
import androidx.compose.ui.viewinterop.AndroidView
import org.json.JSONArray
import org.json.JSONObject

/** The Gradle variant's UI boundary. Java remains responsible for usage, consent and transport. */
open class UiActivity : ComponentActivity() {
    internal var tabEntrance by mutableStateOf<Animatable<Float, AnimationVector1D>?>(null)
        private set
    private var enteredViaTab by mutableStateOf(false)
    private var awaitingTabReturn=false

    override fun onCreate(savedInstanceState:Bundle?) {
        super.onCreate(savedInstanceState)
        enteredViaTab=savedInstanceState?.getBoolean(TAB_SWITCH)?:false
        awaitingTabReturn=savedInstanceState?.getBoolean(TAB_RETURN)?:false
        if(savedInstanceState==null)receiveTab(intent)
    }
    override fun onSaveInstanceState(outState:Bundle){
        outState.putBoolean(TAB_SWITCH,enteredViaTab)
        outState.putBoolean(TAB_RETURN,awaitingTabReturn)
        super.onSaveInstanceState(outState)
    }
    override fun onResume(){
        super.onResume()
        if(awaitingTabReturn){
            awaitingTabReturn=false
            animateTabBody()
        }
    }
    override fun onNewIntent(intent:Intent){
        super.onNewIntent(intent)
        receiveTab(intent)
    }
    private fun receiveTab(intent:Intent){
        if(!intent.getBooleanExtra(TAB_SWITCH,false))return
        intent.removeExtra(TAB_SWITCH)
        enteredViaTab=true
        awaitingTabReturn=false
        animateTabBody()
    }
    private fun animateTabBody(){
        val motion=Settings.Global.getFloat(contentResolver,Settings.Global.ANIMATOR_DURATION_SCALE,1f)>0 &&
            Settings.Global.getFloat(contentResolver,Settings.Global.TRANSITION_ANIMATION_SCALE,1f)>0
        tabEntrance=if(motion)Animatable(0f) else null
    }
    internal fun endEntrance(animation:Animatable<Float, AnimationVector1D>){
        if(tabEntrance===animation)tabEntrance=null
    }
    internal fun openPrimaryTab(tab:String){
        val target=when(tab){
            "home"->MainActivity::class.java
            "chat"->ChatActivity::class.java
            "settings"->SettingsActivity::class.java
            else->return
        }
        if(javaClass==target)return
        fun open(){
            val next=Intent(this,target).addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT or Intent.FLAG_ACTIVITY_NO_ANIMATION)
                .putExtra(TAB_SWITCH,true)
            if(tab=="chat")next.putExtra("openChat",true)
            awaitingTabReturn=true
            startActivity(next)
            overridePendingTransition(0,0)
            // A protected settings session must not be reachable again through system Back.
            if(this is SettingsActivity && AppPrefs.isLocked(this))finish()
        }
        if(tab=="settings")PinGuard.ask(this,Strings.get(this,"Введите PIN"),::open) else open()
    }
    override fun finish(){
        super.finish()
        if(enteredViaTab)overridePendingTransition(0,0)
    }
    private companion object {
        const val TAB_SWITCH="com.example.kletb.TAB_SWITCH"
        const val TAB_RETURN="com.example.kletb.TAB_RETURN"
    }
    private var dashboard by mutableStateOf(JSONObject())
    private var clock by mutableStateOf(Meter())
    private var messages by mutableStateOf(MessageFeed())
    internal var closeDetail:(()->Boolean)?=null

    internal fun view(content:@Composable ()->Unit)=ComposeView(this).apply { setContent { ConmiTheme(content) } }
    private var hideTabs by mutableStateOf(false)
    internal var resetHome:(()->Unit)?=null
    fun showHomeTab(){resetHome?.invoke()}
    fun conversationVisibility(open:Boolean){hideTabs=open}
    fun showRolePrompt(done:Runnable):Boolean{
        super.setContentView(view { Layout(null,{}){Roles{if(Dashboard.select(this,it))done.run()}} })
        return true
    }
    fun nativeNavigation()=true
    fun mountHome(activity:MainActivity):Boolean {
        super.setContentView(view { HomeScreen(activity,dashboard,clock) })
        return true
    }
    fun dashboardChanged(state:JSONObject){ dashboard=state }
    fun clockChanged(left:Long,limit:Int,enabled:Boolean,usage:JSONObject){clock=Meter(left,limit,enabled,usage)}
    fun homeBack():Boolean {
        if(closeDetail?.invoke()==true)return true
        if(enteredViaTab && !isTaskRoot){moveTaskToBack(true);return true}
        return false
    }
    private var reply by mutableStateOf(RuleReply())
    fun mountRules(activity:RuleActivity):Boolean {
        super.setContentView(view { Layout("chat",activity::switchTab){JointRules(activity,reply)} })
        return true
    }
    fun rulesReceived(code:Int,payload:String){reply=RuleReply(reply.sequence+1,code,JSONObject(payload))}
    private var permissionEpoch by mutableIntStateOf(0)
    fun mountLimits(activity:LimitActivity):Boolean {
        super.setContentView(view { PersonalLimits(activity,permissionEpoch) })
        return true
    }
    fun limitsResumed(){permissionEpoch++}
    fun mountSettings(activity:SettingsActivity):Boolean {
        super.setContentView(view { SettingsScreen(activity) })
        return true
    }
    fun sectionFrame(content:View,tab:String):View {
        val screen=this as Appearance
        return view {
            Layout(if(this is ChatActivity && inConversation() && hideTabs)null else tab,
                if(screen is ChatActivity) ::openPrimaryTab else screen::switchTab) {
                AndroidView(factory={content},modifier=Modifier.fillMaxSize())
            }
        }
    }
    fun mountRooms(activity:ChatActivity,rooms:List<String>){
        super.setContentView(view { Layout(if(activity.invitationDirectory()) null else "chat",::openPrimaryTab){RoomDirectory(activity,rooms)} })
    }
    fun mountJoin(activity:ChatActivity,code:String,name:String):Boolean {
        super.setContentView(view { Layout(null,::openPrimaryTab){Join(activity,code,name)} })
        return true
    }
    fun mountInvitation(activity:ChatActivity):Boolean {
        super.setContentView(view { Layout(null,::openPrimaryTab){InvitationScreen(activity)} })
        return true
    }
    fun roomHeader(title:android.widget.TextView,options:android.widget.Button,back:Runnable)=view { RoomHeader(title,options,back::run) }
    fun chatComposer(field:android.widget.EditText,picker:android.widget.Button,send:android.widget.Button)=view { Composer(field,picker,send) }
    fun messageList(activity:ChatActivity):View {
        messages=MessageFeed()
        return view { MessageHistory(messages,activity::viewFile) }
    }
    fun messageListChanged(items:JSONArray?,host:Boolean){messages=MessageFeed(items?:JSONArray(),host)}
}
internal data class RuleReply(val sequence:Int=0,val code:Int=0,val data:JSONObject=JSONObject())
internal data class Meter(val left:Long=-1,val limit:Int=0,val enabled:Boolean=false,val apps:JSONObject=JSONObject())
internal data class MessageFeed(val items:JSONArray=JSONArray(),val host:Boolean=false)
