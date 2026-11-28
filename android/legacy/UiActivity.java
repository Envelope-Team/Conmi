package com.example.kletb;

import android.app.Activity;
import android.view.View;
import org.json.JSONObject;

/** Plain Android implementations for the original javac build. */
class UiActivity extends Activity {
    boolean showRolePrompt(Runnable done){return false;}
    void conversationVisibility(boolean open){}
    void showHomeTab(){}
    boolean nativeNavigation(){return false;}
    boolean mountHome(MainActivity activity) { return false; }
    void dashboardChanged(JSONObject state) {}
    void clockChanged(long left, int limit, boolean enabled, JSONObject usage) {}
    boolean homeBack() { return false; }
    boolean mountRules(RuleActivity activity){return false;}
    void rulesReceived(int code,String payload){}
    boolean mountLimits(LimitActivity activity){return false;}
    void limitsResumed(){}
    boolean mountSettings(SettingsActivity activity) { return false; }
    void mountRooms(ChatActivity activity,java.util.List<String> rooms){}
    boolean mountJoin(ChatActivity activity,String code,String name){return false;}
    boolean mountInvitation(ChatActivity activity) { return false; }
    View sectionFrame(View content, String tab) { return null; }
    View roomHeader(android.widget.TextView title, android.widget.Button options, Runnable back){return null;}
    View chatComposer(android.widget.EditText field, android.widget.Button picker, android.widget.Button send){return null;}
    View messageList(ChatActivity activity) { return null; }
    void messageListChanged(org.json.JSONArray messages, boolean host) {}
}