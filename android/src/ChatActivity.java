package com.example.kletb;

import android.app.*;
import android.content.*;
import android.os.*;
import android.widget.*;
import org.json.*;
import java.net.*;
import java.io.*;
import java.util.UUID;
import java.util.concurrent.*;

public class ChatActivity extends Appearance {
    private final ExecutorService network = Executors.newSingleThreadExecutor();
    private final ExecutorService directory=Executors.newSingleThreadExecutor();
    private volatile int directoryGeneration;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private SharedPreferences prefs;
    private LinearLayout page;
    private TextView status, history;
    private EditText input;
    private EditText taskDraft;
    private Button send,createButton;
    private String mediaKey;
    private Button picker;
    private void pickButton(String key){
        mediaKey=key;picker=button(tr("Прикрепить фото / видео"),()->{
            Intent i=new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
            i.putExtra(Intent.EXTRA_MIME_TYPES,new String[]{"image/jpeg","image/png","image/webp","video/mp4"});
            startActivityForResult(i,81);
        });
        if(!pref(key).isEmpty())picker.setText("Вложение выбрано");
        picker.setOnLongClickListener(v->{prefs.edit().remove(key).apply();picker.setText("Прикрепить");return true;});
    }
    @Override protected void onActivityResult(int req,int result,Intent data){
        super.onActivityResult(req,result,data);
        if(req!=81||result!=RESULT_OK||data==null||data.getData()==null||picker==null)return;
        android.net.Uri uri=data.getData();
        try{getContentResolver().takePersistableUriPermission(uri,Intent.FLAG_GRANT_READ_URI_PERMISSION);}catch(SecurityException ignored){}
        prefs.edit().putString(mediaKey,uri.toString()).apply();picker.setText(screen.equals("chat")?"✓":"Вложение выбрано");
    }
    private JSONObject fileData(String value)throws Exception{
        android.net.Uri uri=android.net.Uri.parse(value);String mime=getContentResolver().getType(uri);
        if(!java.util.Arrays.asList("image/jpeg","image/png","image/webp","video/mp4").contains(mime))throw new IOException("format");
        try(InputStream in=getContentResolver().openInputStream(uri);ByteArrayOutputStream out=new ByteArrayOutputStream()){
            byte[] chunk=new byte[16384];int n;
            while((n=in.read(chunk))!=-1){if(out.size()+n>3145728)throw new IOException("size");out.write(chunk,0,n);}
            return json("mime",mime,"bytes",android.util.Base64.encodeToString(out.toByteArray(),android.util.Base64.NO_WRAP));
        }
    }
    void viewFile(JSONObject file){
        call("media",json("id",file.optString("id")),token,r->{
            try{
                byte[] bytes=android.util.Base64.decode(r.getString("bytes"),android.util.Base64.DEFAULT);
                if(r.optString("mime").equals("video/mp4")){
                    File clip=File.createTempFile("chat-",".mp4",getCacheDir());try(FileOutputStream out=new FileOutputStream(clip)){out.write(bytes);}
                    VideoView v=new VideoView(this);MediaController controls=new MediaController(this);v.setMediaController(controls);
                    AlertDialog d=new AlertDialog.Builder(this).setView(v).setPositiveButton("Закрыть",null).create();d.setOnDismissListener(x->{v.stopPlayback();clip.delete();});d.show();
                    v.setVideoPath(clip.toString());v.start();
                }else{
                    android.graphics.BitmapFactory.Options opt=new android.graphics.BitmapFactory.Options();opt.inJustDecodeBounds=true;
                    android.graphics.BitmapFactory.decodeByteArray(bytes,0,bytes.length,opt);
                    opt.inSampleSize=1;while(Math.max(opt.outWidth,opt.outHeight)/opt.inSampleSize>1600)opt.inSampleSize*=2;opt.inJustDecodeBounds=false;
                    ImageView image=new ImageView(this);image.setAdjustViewBounds(true);image.setImageBitmap(android.graphics.BitmapFactory.decodeByteArray(bytes,0,bytes.length,opt));
                    new AlertDialog.Builder(this).setView(image).setPositiveButton("Закрыть",null).show();
                }
            }catch(Exception e){feedback("Не удалось открыть вложение");}
        });
    }
    private boolean busy, visible;
    private String screen="", base;
    private SharedPreferences contacts;
    private String pref(String key){return prefs.getString(key,"");}
    private String contact(String key,String id){return contacts.getString(key+id,"");}
    private void remember(String key,String id,String value){contacts.edit().putString(key+id,value).apply();}
    String display(String id){String name=contact("name.",id);return name.isEmpty()? "Собеседник · "+id.substring(0,4):name;}
    private void selectRoom(String id){
        room=id; invite=contact("invite.",id);
        prefs.edit().putString("room",id).putString("invite",invite).apply();
    }
    private Runnable afterRead;
    private String inFlight="";
    private String room, invite, token, draftId, draftText;
    private final Runnable poll = new Runnable() {
        public void run() {
            if (!visible || !screen.equals("chat") || room.isEmpty()) return;
            if (!busy) call("read", json(), token, response -> update(response));
            handler.postDelayed(this, 5000);
        }
    };
    private static String random() { return UUID.randomUUID().toString(); }
    private static JSONObject json(String... pairs) {
        JSONObject object = new JSONObject();
        try { for (int i=0;i<pairs.length;i+=2) object.put(pairs[i],pairs[i+1]); }
        catch (JSONException e) { throw new IllegalArgumentException(e); }
        return object;
    }
    public void onCreate(Bundle state) {
        super.onCreate(state);
        prefs=getSharedPreferences("taskChat", MODE_PRIVATE);
        token=prefs.getString("token", "");
        if(token.isEmpty()){token=random();prefs.edit().putString("token",token).apply();}
        base=prefs.getString("base","https://api.pleta.org");
        prefs.edit().putString("base",base).apply();
        contacts=getSharedPreferences("taskContacts",MODE_PRIVATE);
        room=pref("room");invite=pref("invite");
        if(!room.isEmpty()&&!contacts.contains("invite."+room)){
            remember("invite.",room,invite);
            if(prefs.contains("draftText"))prefs.edit().putString("draftText"+room,pref("draftText")).putString("draftId"+room,pref("draftId")).remove("draftText").remove("draftId").apply();
            if(invite.isEmpty())prefs.edit().putString("guestRoom",room).apply();
        }
        if(Dashboard.role(this).isEmpty()) Dashboard.choose(this,()->recreate());
        else openInitial();
    }
    private void openInitial(){
        String id=getIntent().getStringExtra("dashboardRoom");
        String action=getIntent().getStringExtra("dashboardAction");
        boolean host="host".equals(Dashboard.role(this));
        if(!pref("joining").isEmpty()){
            home();room=pref("joining");invite=pref("joiningCode");resumeJoin();
        }else if(getIntent().getData()!=null){
            if(host){home();feedback("Приглашение предназначено для роли «Я участник».");}
            else acceptForm(getIntent().getData().toString());
        }else if(host && id!=null && Dashboard.outgoing(this).contains(id)){
            openRoom(id);
            if("edit".equals(action))startActivity(new Intent(this,RuleActivity.class).putExtra("hostRoom",id));
        }else if(host && "invitations".equals(action)){
            showInvitations();
        }else if(host && "invite".equals(action)){
            compose();
        }else if(!host){
            String guest=prefs.getString("guestRoom",invite.isEmpty()?room:"");
            if(guest.isEmpty())acceptForm("");else openRoom(guest);
        }else home();
    }
    private void resumeJoin(){
        JSONObject data;
        try{data=new JSONObject(prefs.getString("joinData",json("invite",invite).toString()));}
        catch(JSONException e){feedback("Откройте приглашение ещё раз.");return;}
        call("accept",data,token,r->{
            invite="";remember("name.",room,r.optString("author"));
            prefs.edit().putString("guestRoom",room).remove("joinData").apply();
            saveRoom();update(r);
            JSONObject acceptedRule=r.optJSONObject("rule");
            if(acceptedRule!=null&&RuleSet.find(acceptedRule,"device","block","apps").has("kind")&&!LimitActivity.service(this)){
                new AlertDialog.Builder(this).setTitle("Включить лимиты на телефоне").setMessage("Служба Conmi нужна для ограничения приложений. Выберите Conmi в специальных возможностях Android.")
                    .setNegativeButton("Позже",null).setPositiveButton("Открыть настройки",(d,w)->startActivity(new Intent(android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS))).show();
            }
        });
    }
    private LinearLayout section;
    private int dp(int n){return Math.round(n*getResources().getDisplayMetrics().density);}
    private int tone(String ice,String plum,String dark){
        String t=Appearance.current(this);
        if("host".equals(t)){
            switch(ice){
                case "#E3F2FE":return 0xff1b1922;
                case "#F7FBFF":case "#FFFFFF":return 0xff2b2532;
                case "#E4F0FC":return 0xff393141;
                case "#BBDFFF":return 0xff60466a;
                case "#165DA8":return 0xffe3aff0;
                case "#4B6071":return 0xffc7bbcc;
                default:return 0xfff4edf7;
            }
        }
        return android.graphics.Color.parseColor(t.equals("graphite")?dark:t.equals("light")?plum:ice);
    }
    private android.graphics.drawable.GradientDrawable surface(int color,int radius){
        android.graphics.drawable.GradientDrawable d=new android.graphics.drawable.GradientDrawable();
        d.setColor(color); d.setCornerRadius(dp(radius));return d;
    }
    private void page(String title) {
        taskDraft=null;createButton=null;handler.removeCallbacks(poll);afterRead=null;
        ScrollView scroll=new ScrollView(this);
        scroll.setBackgroundColor(tone("#E3F2FE","#FFF7FA","#23262A"));
        page=new LinearLayout(this);page.setOrientation(1);section=page;
        page.setPadding(dp(18),dp(24),dp(18),dp(24));scroll.addView(page);setContentView(scroll);
        TextView heading=label(title);heading.setTextSize(28);heading.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        status=label("");status.setAccessibilityLiveRegion(1);
    }
    private void card(String title){
        section=new LinearLayout(this);section.setOrientation(1);section.setPadding(dp(16),dp(16),dp(16),dp(12));
        section.setBackground(surface(tone("#F7FBFF","#FFFCFD","#34383E"),20));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=dp(12);page.addView(section,lp);
        TextView text=label(title);text.setTextSize(18);text.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
    }
    private TextView label(String s){TextView t=new TextView(this);t.setText(s);t.setTextSize(15);section.addView(t);return t;}
    private EditText field(String hint){
        EditText e=new EditText(this);e.setHint(hint);e.setTextSize(16);e.setPadding(dp(12),dp(10),dp(12),dp(10));
        e.setBackground(surface(tone("#E4F0FC","#F1E8EE","#454A51"),12));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=dp(12);section.addView(e,lp);return e;
    }
    private Button button(String title,Runnable click){
        Button b=new Button(this);b.setText(title);b.setAllCaps(false);b.setTextSize(16);
        b.setBackground(surface(tone("#165DA8","#AC4676","#BEDDF7"),14));b.setTextColor(tone("#FFFFFF","#FFFFFF","#122D34"));b.setMinHeight(dp(48));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=dp(10);section.addView(b,lp);b.setOnClickListener(v->click.run());return b;
    }
    private void feedback(String message){
        status.setText(message);
        Toast.makeText(this,message,Toast.LENGTH_LONG).show();
    }
    private boolean returnToInvitations;
    boolean invitationDirectory(){return "invitations".equals(screen);}
    void showInvitations(){
        if(busy){feedback(tr("Дождитесь ответа сервера"));return;}
        home(true);
    }
    private void home(){home(false);}
    private void home(boolean invitationsOnly){
        if("participant".equals(Dashboard.role(this)) && pref("joining").isEmpty()){
            String guest=pref("guestRoom");
            if(guest.isEmpty())acceptForm("");else openRoom(guest);
            return;
        }
        returnToInvitations=false;
        screen=invitationsOnly?"invitations":"hub";
        if(nativeNavigation() && pref("joining").isEmpty()){
            handler.removeCallbacks(poll);afterRead=null;status=new TextView(this);
            taskDraft=null;createButton=null;
            java.util.List<String> rooms=new java.util.ArrayList<>();
            java.util.List<String> refreshIds=new java.util.ArrayList<>();
            for(String key:contacts.getAll().keySet()){
                if(!key.startsWith("invite."))continue;
                String id=key.substring(7);
                if(contacts.getString(key,"").isEmpty())continue;
                refreshIds.add(id);
                if(invitationsOnly ? !contacts.getBoolean("cmRoom."+id,false) : contacts.getBoolean("accepted."+id,false)){
                    rooms.add(id);
                }
            }
            rooms.sort((x,y)->display(x).compareToIgnoreCase(display(y)));
            mountRooms(this,rooms);
            final int generation=++directoryGeneration;
            for(String id:refreshIds)directory.execute(()->refreshContact(id,null,generation));
            return;
        }
        page(tr("Чат"));
        if(!pref("joining").isEmpty())button("Повторить принятие",()->{
            if(busy){feedback("Дождитесь ответа сервера");return;}
            room=pref("joining");invite=pref("joiningCode");resumeJoin();
        });
        if("host".equals(Dashboard.role(this)))button("Дать задание",()->compose());
        else button(tr("Ввести код приглашения"),()->acceptForm(""));
        card(tr("Мои собеседники"));
        java.util.List<String> ids=new java.util.ArrayList<>();
        for(String key:contacts.getAll().keySet())if(key.startsWith("invite."))ids.add(key.substring(7));
        java.util.Collections.sort(ids,(x,y)->display(x).compareToIgnoreCase(display(y)));
        if(ids.isEmpty())label("Здесь появятся ваши приглашения и люди, с которыми вы общаетесь.");
        final int generation=++directoryGeneration;
        for(String id:ids){
            String note=contact("note.",id);
            LinearLayout row=new LinearLayout(this);row.setGravity(android.view.Gravity.CENTER_VERTICAL);section.addView(row);
            Button chat=new Button(this);chat.setAllCaps(false);chat.setText(display(id));row.addView(chat,new LinearLayout.LayoutParams(0,-2,1));
            chat.setOnClickListener(v->openRoom(id));
            Button edit=new Button(this);edit.setAllCaps(false);edit.setText("Заметка");row.addView(edit);edit.setOnClickListener(v->note(id));
            for(Button item:new Button[]{chat,edit}){item.setBackground(surface(tone("#E4F0FC","#F1E8EE","#454A51"),18));item.setTextColor(tone("#10283D","#321833","#FFFFFF"));item.setElevation(0);}
            LinearLayout.LayoutParams ep=new LinearLayout.LayoutParams(-2,-2);ep.leftMargin=dp(8);edit.setLayoutParams(ep);
            if(!note.isEmpty())label(note);
            directory.execute(()->refreshContact(id,chat,generation));
        }
    }
    private void refreshContact(String id,Button row,int generation){
        if(Thread.currentThread().isInterrupted()||generation!=directoryGeneration)return;
        HttpURLConnection conn=null;
        try{
            conn=(HttpURLConnection)new URL(base+"/"+id+"/meta").openConnection();
            conn.setConnectTimeout(3500);conn.setReadTimeout(3500);conn.setInstanceFollowRedirects(false);
            conn.setRequestMethod("POST");conn.setDoOutput(true);conn.setRequestProperty("Authorization","Bearer "+token);
            try(OutputStream o=conn.getOutputStream()){o.write(new byte[]{123,125});}
            int http=conn.getResponseCode();
            if(http==404 && contacts.getBoolean("cmRoom."+id,false)){
                runOnUiThread(()->{
                    if(!isDestroyed() && directoryGeneration==generation)
                        contacts.edit().putBoolean("closed."+id,true).apply();
                });
                return;
            }
            if(http!=200)return;
            TrustedClock.sync(this,conn.getDate());
            try(BufferedReader reader=new BufferedReader(new InputStreamReader(conn.getInputStream(),"UTF-8"))){
                JSONObject data=new JSONObject(reader.readLine());
                runOnUiThread(()->{
                    if(isDestroyed()||(!screen.equals("hub")&&!invitationDirectory())||generation!=directoryGeneration)return;
                    String name=data.optString("name");if(!name.isEmpty())remember("name.",id,name);
                    boolean accepted=data.optBoolean("accepted"); boolean changed=contacts.getBoolean("accepted."+id,false)!=accepted;
                    contacts.edit().putBoolean("accepted."+id,accepted).putBoolean("closed."+id,data.optBoolean("declined")).apply();
                    if(row!=null)row.setText(accepted?display(id):data.optBoolean("declined")?"Приглашение отклонено":"Ожидает принятия · "+id.substring(0,4));
                    if(changed && screen.equals("hub"))home(false);
                });
            }
        }catch(Exception ignored){}finally{if(conn!=null)conn.disconnect();}
    }
    String pendingInvitationCode(String id){
        if(contacts.getBoolean("accepted."+id,false) || contacts.getBoolean("closed."+id,false))return "";
        return contacts.getString("code."+id,"").trim();
    }
    void copyInvitationCode(String id){
        String code=pendingInvitationCode(id);
        if(!code.isEmpty())copyCode(code);
    }
    void shareInvitationCode(String id){
        String code=pendingInvitationCode(id);
        if(!code.isEmpty())shareCode(code);
    }
    void copyCode(CharSequence code){
        ((android.content.ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("Conmi",code));
        Toast.makeText(this,tr("Код скопирован"),Toast.LENGTH_SHORT).show();
    }
    void shareCode(String code){
        startActivity(Intent.createChooser(new Intent(Intent.ACTION_SEND).setType("text/plain")
            .putExtra(Intent.EXTRA_TEXT,code),"Отправить код"));
    }
    private void forgetInvitation(String id){
        android.content.SharedPreferences.Editor edit=contacts.edit();
        for(String prefix:new String[]{
            "invite.","code.","name.","note.","invitationTitle.",
            "accepted.","closed.","author.","rule."
        })edit.remove(prefix+id);
        edit.apply();
        if(id.equals(pref("room"))){
            prefs.edit().remove("room").remove("invite").apply();
            room="";invite="";
        }
        home(true);
    }

    void deleteDeclinedInvitation(String id){
        if(!"host".equals(Dashboard.role(this)))return;
        if(!contacts.getBoolean("closed."+id,false) ||
           contacts.getBoolean("accepted."+id,false))return;
        new AlertDialog.Builder(this)
            .setTitle("Удалить приглашение?")
            .setMessage("Запись исчезнет из списка на этом телефоне.")
            .setNegativeButton("Отмена",null)
            .setPositiveButton("Удалить",(dialog,which)->forgetInvitation(id))
            .show();
    }

    void revokeInvitation(String id){
        if(!"host".equals(Dashboard.role(this)))return;
        if(pendingInvitationCode(id).isEmpty())return;
        new AlertDialog.Builder(this)
            .setTitle("Отменить приглашение?")
            .setMessage("Код перестанет работать. Это действие нельзя отменить.")
            .setNegativeButton("Назад",null)
            .setPositiveButton("Отменить приглашение",(dialog,which)->{
                if(busy){
                    Toast.makeText(this,"Дождитесь ответа сервера",Toast.LENGTH_LONG).show();
                    return;
                }
                busy=true;
                network.execute(()->{
                    HttpURLConnection conn=null;
                    int responseCode=0;
                    try{
                        conn=(HttpURLConnection)new URL(base+"/"+id+"/revoke").openConnection();
                        conn.setConnectTimeout(10000);
                        conn.setReadTimeout(10000);
                        conn.setInstanceFollowRedirects(false);
                        conn.setRequestMethod("POST");
                        conn.setDoOutput(true);
                        conn.setRequestProperty("Authorization","Bearer "+token);
                        conn.setRequestProperty("Content-Type","application/json");
                        try(OutputStream stream=conn.getOutputStream()){
                            stream.write("{}".getBytes("UTF-8"));
                        }
                        responseCode=conn.getResponseCode();
                        TrustedClock.sync(this,conn.getDate());
                    }catch(Exception ignored){
                    }finally{
                        if(conn!=null)conn.disconnect();
                    }
                    final int result=responseCode;
                    runOnUiThread(()->{
                        busy=false;
                        if(isDestroyed()||isFinishing())return;
                        if(result==200){
                            forgetInvitation(id);
                            Toast.makeText(this,"Приглашение отменено",Toast.LENGTH_LONG).show();
                        }else{
                            String message=result==409
                                ?"Приглашение уже изменилось. Обновите список."
                                :result==403
                                ?"Нет прав на отмену приглашения."
                                :"Не удалось отменить приглашение. Проверьте сервер и соединение.";
                            Toast.makeText(this,message,Toast.LENGTH_LONG).show();
                        }
                    });
                });
            }).show();
    }
    void note(String id){
        EditText edit=new EditText(this);edit.setHint("Видна только вам");edit.setText(contact("note.",id));
        edit.setFilters(new android.text.InputFilter[]{new android.text.InputFilter.LengthFilter(240)});
        new AlertDialog.Builder(this).setTitle("Заметка · "+display(id)).setView(edit).setNegativeButton(tr("Отмена"),null)
            .setPositiveButton(tr("Сохранить"),(d,w)->{remember("note.",id,edit.getText().toString().trim());home();}).show();
    }
    void openRoom(String id){returnToInvitations=invitationDirectory();selectRoom(id);conversation();startPolling();}
    private Spinner choices(String... items){
        Spinner spinner=new Spinner(this);
        LinearLayout.LayoutParams spacing=new LinearLayout.LayoutParams(-1,-2);spacing.setMargins(0,dp(4),0,dp(12));spinner.setLayoutParams(spacing);
        spinner.setMinimumHeight(dp(48));spinner.setPadding(dp(10),dp(4),dp(10),dp(4));
        ArrayAdapter<String> adapter=new ArrayAdapter<String>(this,android.R.layout.simple_spinner_dropdown_item,items){
            @Override public android.view.View getView(int position,android.view.View reuse,android.view.ViewGroup parent){
                TextView text=(TextView)super.getView(position,reuse,parent);
                text.setSingleLine(false);text.setTextSize(15);return text;
            }
        };
        spinner.setAdapter(adapter);section.addView(spinner);return spinner;
    }
    private TextView dayLabel;private Spinner daySpinner;
    private int taskType(Spinner kind,Spinner strategy){int i=kind.getSelectedItemPosition();return i==4?5:i==0&&strategy.getSelectedItemPosition()==1?4:i;}
    private void submitInvitation(JSONObject data,String name,String note)throws JSONException{
        submitInvitation(data,name,note,"");
    }
    private void submitInvitation(JSONObject data,String name,String note,String title)throws JSONException{
            String signature=data.toString();
            boolean retry=signature.equals(pref("pendingSignature"));
            room=retry?pref("pendingRoom"):random();invite=retry?pref("pendingInvite"):random();
            prefs.edit().putString("authorDraft",name).putString("taskDraft",note).putString("pendingSignature",signature)
                .putString("invitationTitleDraft",title).putString("pendingRoom",room).putString("pendingInvite",invite).apply();
            data.put("invite",invite);
            call("create",data,token,r->{
                if(r.optString("code").isEmpty()){feedback("Обновите сервер Conmi до 0.7 и повторите.");return;}
                if(!title.isEmpty())remember("invitationTitle.",room,title);
                prefs.edit().remove("invitationTitleDraft").remove("createFile").apply();remember("code.",room,r.optString("code"));saveRoom();
            });
    }
    private CheckBox checkbox(String key){
        CheckBox box=new CheckBox(this);box.setText(tr(key));box.setMinHeight(dp(46));section.addView(box);return box;
    }
    private Spinner numberedChoices(int count,int step,String unit){
        String[] values=new String[count];
        for(int i=0;i<count;i++)values[i]=(i+1)*step+" "+tr(unit);
        return choices(values);
    }
    boolean inConversation(){return "chat".equals(screen);}
    private boolean nativeHistory;
    void createFromCompose(String title,String name,String note,JSONObject plan,String attachment) {
        if(busy){feedback(tr("Дождитесь ответа сервера"));return;}
        if(!"host".equals(Dashboard.role(this)) || (!attachment.isEmpty() && Dashboard.outgoing(this).size()>=Dashboard.CAPACITY)){feedback(tr("Все места заняты"));return;}
        if(name.trim().isEmpty()||name.length()>50||note.length()>500){feedback(tr("Проверьте имя и комментарий"));return;}
        try {
            JSONObject data=json("text",note.isEmpty()?tr("Приглашение"):note,"author",name);
            data.put("plan",plan);
            if(!attachment.isEmpty()){
                data.put("localFile",attachment);
                submitInvitation(data,name,note,title);
                return;
            }
            data.put("title",title);data.put("text",note);
            String signature=data.toString();
            String id=signature.equals(pref("cmDraft"))?pref("cmDraftId"):random();
            prefs.edit().putString("cmDraft",signature).putString("cmDraftId",id).apply();
            data.put("id",id);
            call("enrollment/create",data,token,result->{
                prefs.edit().remove("cmDraft").remove("cmDraftId").putString("authorDraft",name)
                    .putString("cmOpen",result.optString("code")).apply();
                showInvitations();feedback(tr("Постоянный код создан"));
            });
        } catch(JSONException ex){feedback(tr("Не удалось подготовить задание"));}
    }
    void compose(){
        screen="compose";status=new TextView(this);taskDraft=null;createButton=null;handler.removeCallbacks(poll);afterRead=null;
        if(mountInvitation(this))return;
        page(tr("Создать приглашение"));card(tr("Виды ограничений"));
        EditText author=field(tr("Ваше имя"));author.setSingleLine(true);author.setText(pref("authorDraft"));
        LinearLayout outer=section;
        CheckBox apps=checkbox("Лимит категории приложений");
        LinearLayout nested=column();nested.setPaddingRelative(dp(16),0,0,0);outer.addView(nested);section=nested;
        String[] groups={"Мессенджеры","Соцсети","Видео","Игры","Браузеры","Другие"};
        CheckBox[] categories=new CheckBox[groups.length];Spinner[] limits=new Spinner[groups.length];
        for(int i=0;i<groups.length;i++){categories[i]=checkbox(groups[i]);limits[i]=numberedChoices(56,15,"мин");limits[i].setSelection(1);}
        section=outer;CheckBox device=checkbox("Общий дневной лимит устройства");
        Spinner total=numberedChoices(56,15,"мин");CheckBox night=checkbox("Время сна");
        TextView hint=label(tr("Пауза интернета по расписанию"));
        Button from=timeButton(tr("Начало"),"23:00"),to=timeButton(tr("Конец"),"07:00");
        checkbox("Block Adult").setEnabled(false);label(tr("Недоступно на Android"));
        label(tr("Срок после принятия"));Spinner days=numberedChoices(30,1,"дн.");
        taskDraft=field(tr("Комментарий"));taskDraft.setText(pref("taskDraft"));
        JSONObject old=Dashboard.object(pref("pendingSignature")).optJSONObject("plan");
        if(old!=null){
            days.setSelection(Math.max(0,old.optInt("days",1)-1));
            int index=Math.max(0,old.optInt("minutes",30)/15-1);
            switch(old.optString("kind")){
                case "apps": apps.setChecked(true);
                    for(int i=0;i<groups.length;i++)if(groups[i].equals(old.optString("group"))){categories[i].setChecked(true);limits[i].setSelection(index);}
                    break;
                case "device":device.setChecked(true);total.setSelection(index);break;
                case "night":night.setChecked(true);from.setTag(old.optString("start"));to.setTag(old.optString("end"));
                    from.setText(tr("Начало")+" · "+from.getTag());to.setText(tr("Конец")+" · "+to.getTag());break;
            }
        }
        button(tr("Другие приглашения"),this::legacyCompose);
        TextView notice=label("");
        createButton=button(tr("Создать код"),()->{
            if(busy)return;
            int chosen=0;
            if(apps.isChecked())for(CheckBox category:categories)if(category.isChecked())chosen++;
            if((apps.isChecked() && chosen==0) || chosen+(device.isChecked()?1:0)+(night.isChecked()?1:0)!=1){
                feedback(tr("Поддерживается одно правило на приглашение"));return;
            }
            String name=author.getText().toString().trim(),note=taskDraft.getText().toString().trim();
            if(name.isEmpty()||name.length()>50){author.setError(tr("Введите имя до 50 символов"));return;}
            if(note.length()>500){taskDraft.setError(tr("До 500 символов"));return;}
            try{
                String kind=apps.isChecked()?"apps":device.isChecked()?"device":"night";
                JSONObject plan=json("kind",kind);plan.put("days",days.getSelectedItemPosition()+1);
                if(apps.isChecked()){
                    for(int i=0;i<groups.length;i++)if(categories[i].isChecked())
                        plan.put("group",groups[i]).put("minutes",(limits[i].getSelectedItemPosition()+1)*15);
                }else if(device.isChecked())plan.put("minutes",(total.getSelectedItemPosition()+1)*15);
                else{
                    if(from.getTag().equals(to.getTag())){feedback(tr("Начало и конец должны различаться"));return;}
                    plan.put("start",from.getTag()).put("end",to.getTag());
                }
                String title=apps.isChecked()?"Лимит категории приложений":device.isChecked()?"Общий дневной лимит устройства":"Время сна";
                JSONObject data=json("text",note.isEmpty()?tr(title):note,"author",name);data.put("plan",plan);
                submitInvitation(data,name,note);
            }catch(JSONException e){feedback(tr("Не удалось подготовить задание"));}
        });
        Runnable refresh=()->{
            nested.setVisibility(apps.isChecked()?0:8);total.setVisibility(device.isChecked()?0:8);
            int count=(device.isChecked()?1:0)+(night.isChecked()?1:0),activeCategories=0;
            for(int i=0;i<groups.length;i++){
                limits[i].setVisibility(categories[i].isChecked()?0:8);
                if(apps.isChecked()&&categories[i].isChecked())activeCategories++;
            }
            count+=activeCategories;
            for(android.view.View v:new android.view.View[]{from,to,hint})v.setVisibility(night.isChecked()?0:8);
            notice.setText(count>1?tr("Поддерживается одно правило на приглашение"):"");
            createButton.setEnabled(count==1&&(!apps.isChecked()||activeCategories==1));
        };
        for(CheckBox box:categories)box.setOnCheckedChangeListener((b,v)->refresh.run());
        for(CheckBox box:new CheckBox[]{apps,device,night})box.setOnCheckedChangeListener((b,v)->refresh.run());
        refresh.run();
    }
    void legacyCompose(){
        if(Dashboard.outgoing(this).size()>=Dashboard.CAPACITY){
            feedback("Все 10 мест заняты участниками или открытыми приглашениями.");return;
        }
        screen="compose";page(tr("Создать приглашение"));
        java.util.List<String> existing=new java.util.ArrayList<>();
        for(String key:contacts.getAll().keySet())if(key.startsWith("invite.")&&!contacts.getString(key,"").isEmpty()&&contacts.getBoolean("accepted."+key.substring(7),false))existing.add(key.substring(7));
        if(!existing.isEmpty())button("Выбрать существующего собеседника",()->{
            String[] names=new String[existing.size()];for(int i=0;i<names.length;i++)names[i]=display(existing.get(i));
            new AlertDialog.Builder(this).setTitle("Кому дать задание?").setItems(names,(dialog,i)->{
                selectRoom(existing.get(i));openRoom(room);startActivity(new Intent(this,RuleActivity.class));
            }).show();
        });
        card("Условия приглашения");
        label("Ваше имя");
        EditText author=field("Ваше имя для собеседника");author.setText(pref("authorDraft"));author.setSingleLine(true);
        label("Вид ограничения");Spinner kind=choices("Лимит категории приложений","Ограничение интернета по времени","Ограничение времени работы телефона","Отправить сообщение","Запросить список приложений");
        TextView strategyLabel=label("Правило категории");Spinner strategy=choices("Дневной лимит категории","Заблокировать категорию на время");
        TextView groupTitle=label("Приложения на телефоне получателя");Spinner group=choices("Мессенджеры","Соцсети","Видео","Игры","Браузеры","Другие");
        TextView minutesTitle=label("Общий дневной лимит категории");String[] budgets=new String[56];
        for(int i=0;i<56;i++){int n=(i+1)*15;budgets[i]=(n/60>0?n/60+" ч ":"")+(n%60>0?n%60+" мин":"");}
        Spinner minutes=choices(budgets);minutes.setSelection(1);
        Button start=timeButton("Начало","23:00"), end=timeButton("Конец","07:00");
        AdapterView.OnItemSelectedListener refreshKind=new AdapterView.OnItemSelectedListener(){
            public void onNothingSelected(AdapterView<?> parent){}
            public void onItemSelected(AdapterView<?> parent,android.view.View v,int i,long id){
                i=taskType(kind,strategy);strategy.setVisibility(i==0||i==4?0:8);strategyLabel.setVisibility(strategy.getVisibility());
                for(android.view.View item:new android.view.View[]{groupTitle,group,minutesTitle,minutes})item.setVisibility(i==0||i==4?0:8);
                minutes.setVisibility(i==0||i==2||i==4?0:8);minutesTitle.setVisibility(minutes.getVisibility());picker.setVisibility(i==3?0:8);
                minutesTitle.setText(i==2?"Дневной лимит телефона":i==4?"На сколько закрыть приложения":"Общий дневной лимит категории");
                if(dayLabel!=null){dayLabel.setVisibility(i==4||i==5?8:0);daySpinner.setVisibility(dayLabel.getVisibility());}
                start.setVisibility(i==1?0:8);end.setVisibility(start.getVisibility());
            }
        };kind.setOnItemSelectedListener(refreshKind);strategy.setOnItemSelectedListener(refreshKind);
        dayLabel=label("Срок после принятия");String[] days=new String[30];for(int i=0;i<30;i++)days[i]=(i+1)+" дн.";Spinner duration=choices(days);daySpinner=duration;
        label("Комментарий или текст задания");
        EditText task=field("Комментарий или текст задания");taskDraft=task;task.setText(pref("taskDraft"));
        pickButton("createFile");
        try{
            JSONObject pending=new JSONObject(pref("pendingSignature"));JSONObject p=pending.getJSONObject("plan");
            int type=java.util.Arrays.asList("apps","internet","device","text","block","connect").indexOf(p.optString("kind"));
            if(type>=0){kind.setSelection(type==4?0:type==5?4:type);strategy.setSelection(type==4?1:0);}
            if(type==0||type==4){
                for(int i=0;i<group.getCount();i++)if(group.getItemAtPosition(i).equals(p.optString("group")))group.setSelection(i);
                minutes.setSelection(p.optInt("minutes",30)/15-1);
            }
            if(type==2)minutes.setSelection(p.optInt("minutes",30)/15-1);
            if(type==1){
                start.setTag(p.getString("start"));end.setTag(p.getString("end"));start.setText("Начало · "+start.getTag());end.setText("Конец · "+end.getTag());
            }
            duration.setSelection(p.getInt("days")-1);
        }catch(JSONException ignored){}
        createButton=button(tr("Создать код"),()->{
            if(busy){feedback("Создаём приглашение…");return;}
            String name=author.getText().toString().trim(),note=task.getText().toString().trim();
            if(name.isEmpty()||name.length()>50){author.setError(tr("Введите имя до 50 символов"));return;}
            int k=taskType(kind,strategy);
            if((k==3&&note.isEmpty()&&pref("createFile").isEmpty())||note.length()>500){task.setError(tr("Введите текст до 500 символов"));return;}
            if((k==1)&&start.getTag().equals(end.getTag())){feedback(tr("Начало и конец должны различаться"));return;}
            JSONObject p=json("kind",new String[]{"apps","internet","device","text","block","connect"}[k]);
            try{
                p.put("days",(k==4||k==5)?1:duration.getSelectedItemPosition()+1);
                if(k==0||k==4){p.put("group",group.getSelectedItem());p.put("minutes",(minutes.getSelectedItemPosition()+1)*15);}
                if(k==2)p.put("minutes",(minutes.getSelectedItemPosition()+1)*15);
                if(k==1){p.put("start",start.getTag());p.put("end",end.getTag());}
                JSONObject data=json("text",note.isEmpty()?(k==4?strategy.getSelectedItem().toString():kind.getSelectedItem().toString()):note,"author",name);data.put("plan",p);
                if(k==3&&!pref("createFile").isEmpty())data.put("localFile",pref("createFile"));
                submitInvitation(data,name,note);
            }catch(JSONException e){feedback(tr("Не удалось подготовить задание"));}
        });
    }
    private Button timeButton(String title,String initial){
        Button b=button(title+" · "+initial,()->{});b.setTag(initial);
        b.setOnClickListener(v->{String[] t=b.getTag().toString().split(":");
            new TimePickerDialog(this,(picker,h,m)->{String time=String.format(java.util.Locale.ROOT,"%02d:%02d",h,m);b.setTag(time);b.setText(title+" · "+time);},Integer.parseInt(t[0]),Integer.parseInt(t[1]),true).show();});return b;
    }
    private void acceptForm(String initial){
        screen="accept";handler.removeCallbacks(poll);afterRead=null;status=new TextView(this);taskDraft=null;createButton=null;
        if(mountJoin(this,initial,pref("myGuestName")))return;
        page(tr("Подключиться по коду"));card(tr("Приглашение"));
        EditText code=field(tr("Код CN-… или старая ссылка"));code.setText(initial);
        EditText name=field(tr("Ваше имя для автора (по желанию)"));name.setSingleLine(true);name.setText(pref("myGuestName"));
        button(tr("Посмотреть условия"),()->previewCode(code.getText().toString(),name.getText().toString()));
        button(tr("Демо заявки на этом телефоне"),()->switchTab("demoJoin"));
    }
    void previewCode(String raw,String name){
            if(busy){feedback("Проверяем приглашение…");return;}
            String value=Invitation.parse(raw.trim());
            if(value.isEmpty()){feedback(tr("Вставьте весь код или сообщение с приглашением"));return;}
            String guestName=name.trim();
            if(guestName.length()>50){feedback(tr("До 50 символов"));return;}
            prefs.edit().putString("myGuestName",guestName).apply();
            if(value.startsWith("CM-")){feedback("Откройте постоянный код в Compose-версии Conmi.");return;}
            if(value.startsWith("CN-")){
                call("resolve",json("code",value),"",r->{room=r.optString("room");invite=r.optString("invite");showPreview(r);});
            }else{
                String[] ids=value.split("/");room=ids[0];invite=ids[1];
                call("preview",json(),invite,r->showPreview(r));
            }
    }
    void confirmEnrollment(String code,JSONObject terms){
        if(busy || !"participant".equals(Dashboard.role(this)) || !code.equals(pref("cmPending")) || !pref("guestRoom").isEmpty())return;
        try{
            JSONObject preview=new JSONObject(terms.toString());
            preview.put("task",terms.optString("text"));preview.put("cmCode",code);
            showPreview(preview);
        }catch(JSONException e){feedback("Не удалось прочитать условия");}
    }
    void enterEnrollmentRoom(String id,String author){
        if(!"participant".equals(Dashboard.role(this)) || id.isEmpty() || (!pref("guestRoom").isEmpty() && !pref("guestRoom").equals(id)))return;
        if(contacts.getBoolean("ended."+id,false)){prefs.edit().remove("cmPending").apply();feedback("Эта переписка завершена на телефоне");return;}
        room=id;invite="";
        contacts.edit().putString("invite."+id,"").putString("name."+id,author).putBoolean("accepted."+id,true).putBoolean("cmRoom."+id,true).apply();
        prefs.edit().putString("guestRoom",id).putString("room",id).putString("invite","").remove("cmPending").apply();
        openRoom(id);
    }
    private void showPreview(JSONObject r){
        if(!r.has("cmCode") && contacts.contains("invite."+room)){feedback("Это приглашение уже есть в ваших собеседниках.");return;}
        if(!pref("guestRoom").isEmpty()&&!room.equals(pref("guestRoom"))){feedback("Сначала завершите текущее входящее задание в его чате.");return;}
        JSONObject plan=r.optJSONObject("plan");
        if(plan!=null && "bundle".equals(plan.optString("kind")) && plan.optInt("version")!=1){
            feedback(tr("Обновите Conmi для этого приглашения"));return;
        }
        boolean bundled=plan!=null && "bundle".equals(plan.optString("kind"));
        if(bundled && RuleSet.find(plan,"apps").has("kind")){
            busy=true;status.setText(tr("Проверяем приложения на этом телефоне…"));
            network.execute(()->{
                JSONArray matches=new JSONArray();java.util.Set<String> matchedGroups=new java.util.HashSet<>();
                boolean ready=false;
                try{
                    JSONArray all=Catalog.scan(this,false,true);
                    for(int i=0;i<all.length();i++){
                        JSONObject app=all.getJSONObject(i);boolean selected=false;
                        for(JSONObject item:RuleSet.items(plan))if("apps".equals(item.optString("kind")) && RuleSet.matches(item,app)){
                            matchedGroups.add(item.optString("group"));selected=true;
                        }
                        if(selected)matches.put(app);
                    }
                    ready=true;
                    for(JSONObject item:RuleSet.items(plan))if("apps".equals(item.optString("kind")) && !matchedGroups.contains(item.optString("group")))ready=false;
                }catch(Exception ignored){}
                final boolean valid=ready;
                runOnUiThread(()->{busy=false;if(isDestroyed()||isFinishing())return;
                    if(valid)confirm(r,matches);else feedback(tr("Не для всех категорий найдены приложения"));});
            });return;
        }
        if(plan!=null&&java.util.Arrays.asList("apps","block").contains(plan.optString("kind"))){
            busy=true;status.setText("Проверяем приложения на этом телефоне…");
            network.execute(()->{JSONArray matches=new JSONArray();boolean ok=true;
                try{JSONArray all=Catalog.scan(this,false);for(int i=0;i<all.length();i++){JSONObject a=all.getJSONObject(i);
                    if(plan.optString("group").equals(a.optString("group")))matches.put(a);}}
                catch(Exception e){ok=false;}boolean scanned=ok;
                runOnUiThread(()->{busy=false;if(isFinishing()||isDestroyed())return;
                    if(!scanned||matches.length()==0){feedback(scanned?"На телефоне нет приложений выбранной категории.":"Не удалось прочитать приложения.");return;}
                    confirm(r,matches);});
            });
        }else confirm(r,new JSONArray());
    }
    private String durationText(int n){int h=n/60,m=n%60;return h==0?m+" мин":m==0?h+" ч":h+" ч "+m+" мин";}
    private void confirm(JSONObject r,JSONArray apps){
        JSONObject p=r.optJSONObject("plan");String author=r.optString("author");
        StringBuilder text=new StringBuilder(r.optString("task")).append("\n");
        if(p!=null && "bundle".equals(p.optString("kind"))){
            text.append("\n").append(tr("Срок после принятия")).append(" · ").append(p.optInt("days")).append(" ").append(tr("дн."));
            for(JSONObject item:RuleSet.items(p)){
                text.append("\n");
                switch(item.optString("kind")){
                    case "apps":
                        text.append(tr(item.optString("group"))).append(" · ").append(durationText(item.optInt("minutes")));
                        for(int i=0;i<apps.length();i++)if(RuleSet.matches(item,apps.optJSONObject(i)))text.append("\n  ").append(apps.optJSONObject(i).optString("name"));
                        break;
                    case "device":text.append(tr("Общий дневной лимит устройства")).append(" · ").append(durationText(item.optInt("minutes")));break;
                    case "night":text.append(tr("Пауза интернета по расписанию")).append(" · ").append(item.optString("start")).append("–").append(item.optString("end"));break;
                    case "connect":text.append(tr("Запрос каталога приложений · вы решаете в чате"));break;
                    default:feedback(tr("Обновите Conmi для этого приглашения"));return;
                }
            }
            if(apps.length()>0)text.append("\n").append(tr("При принятии автор увидит перечисленные приложения."));
        }else if(p!=null){
            if("connect".equals(p.optString("kind")))text.append("\nАвтор просит поделиться каталогом. Вы сможете выбрать это в чате.");
            else if(!"block".equals(p.optString("kind")))text.append("\nСрок: ").append(p.optInt("days")).append(" дн.");
            if(apps.length()>0){text.append("\n").append(p.optString("group")).append("block".equals(p.optString("kind"))?" · заблокировать на ":" · суммарно ").append(durationText(p.optInt("minutes"))).append("block".equals(p.optString("kind"))?" после принятия\n":" в день\n");
                text.append("block".equals(p.optString("kind"))?"Будут заблокированы: ":"Общий лимит для: ");
                for(int i=0;i<apps.length();i++)text.append(i==0?"":", ").append(apps.optJSONObject(i).optString("name"));
                text.append("\nПри принятии автор увидит перечисленные приложения.");}
            if("device".equals(p.optString("kind")))text.append("\nЛимит телефона: ").append(p.optInt("minutes")).append(" мин в день");
            if(p.has("start"))text.append("\nПауза сети: ").append(p.optString("start")).append(" – ").append(p.optString("end"));
        }
        if(r.optJSONObject("attachment")!=null)text.append("\nВложение откроется в чате.");text.append("\n\nПосле принятия откроется переписка с автором.");
        status.setText("");new AlertDialog.Builder(this).setTitle(author.isEmpty()?"Вам пришло задание":"Вам пришло задание от "+author)
            .setMessage(text.toString()).setNegativeButton(tr(r.has("cmCode")?"Позже":"Отклонить"),(d,w)->{if(!r.has("cmCode"))call("decline",json(),invite,ignored->{home();feedback(tr("Приглашение отклонено"));});})
            .setPositiveButton(tr("Принять"),(d,w)->{try{
                JSONObject data=json("invite",invite,"name",pref("myGuestName"));data.put("confirmPlan",true);data.put("apps",apps);
                if(p!=null && "bundle".equals(p.optString("kind")))data.put("bundleVersion",1);
                if(r.has("cmCode")){
                    String code=r.getString("cmCode");
                    if(!code.equals(pref("cmPending")) || !pref("guestRoom").isEmpty())return;
                    data.remove("invite");data.put("code",code);
                    call("enrollment/confirm",data,token,response->enterEnrollmentRoom(response.optString("room"),author));
                    return;
                }
                prefs.edit().putString("joining",room).putString("joiningCode",invite).putString("joinData",data.toString()).apply();resumeJoin();
            }catch(JSONException e){feedback("Откройте приглашение ещё раз");}}).show();
    }
    private void saveRoom(){
        remember("invite.",room,invite);selectRoom(room);
        prefs.edit().remove("taskDraft").remove("pendingSignature").remove("joining").remove("joiningCode").apply();
        conversation();startPolling();
    }
    @Override public void onBackPressed(){
        if(busy&&!screen.equals("chat")){feedback("Запрос выполняется…");return;}
        if(screen.equals("chat")&&settingsOpen){options.performClick();return;}
        if(screen.equals("chat") && returnToInvitations){home(true);return;}
        if(screen.equals("hub") || !"host".equals(Dashboard.role(this)))super.onBackPressed();else home();
    }
    private Button ask,yes,no;
    private TextView extraStatus;
    private JSONObject latestRule;
    private void extra(String action,String choice){
        if(busy){status.setText("Обновляем чат. Повторите через секунду.");return;}
        if(latestRule==null)return;
        String rule=latestRule.optString("id");
        // Полночь по доверенному времени: срок «+15 минут» не зависит от системных часов.
        java.util.Calendar midnight=TrustedClock.calendar(this);midnight.add(java.util.Calendar.DATE,1);
        midnight.set(java.util.Calendar.HOUR_OF_DAY,0);midnight.set(java.util.Calendar.MINUTE,0);midnight.set(java.util.Calendar.SECOND,0);midnight.set(java.util.Calendar.MILLISECOND,0);
        String key=rule+":"+midnight.getTimeInMillis();
        String request=UUID.nameUUIDFromBytes(key.getBytes(java.nio.charset.StandardCharsets.UTF_8)).toString();
        JSONObject x=latestRule.optJSONObject("extra");
        if(!action.equals("extraAsk")&&x!=null)request=x.optString("id");
        call(action,json("rule",rule,"id",request,"end",Long.toString(midnight.getTimeInMillis()),"choice",choice),token,r->update(r));
    }
    private void extraControls(JSONObject rule){
        latestRule=rule;
        boolean active=rule!=null && rule.optString("kind").equals("apps") && rule.optString("state").equals("accepted") && rule.optLong("until")>TrustedClock.now(this);
        JSONObject x=active?rule.optJSONObject("extra"):null;
        String state=x!=null && x.optLong("end")>TrustedClock.now(this)?x.optString("state"):"";
        boolean guest=invite.isEmpty(),pending=state.equals("pending");
        ask.setVisibility(active && guest && state.isEmpty()?0:8);
        yes.setVisibility(!guest && pending?0:8);no.setVisibility(yes.getVisibility());
        StringBuilder names=new StringBuilder();JSONArray apps=active?rule.optJSONArray("apps"):null;
        if(apps!=null)for(int i=0;i<apps.length();i++){if(i>0)names.append(", ");names.append(apps.optJSONObject(i).optString("name"));}
        extraStatus.setText(active?"Группа: "+names+" · "+Budget.minutes(this,rule)+" мин сегодня"+
            (pending?" · Запрошено +15 мин":state.equals("approved")?" · Одобрено, ждём телефон":state.equals("applied")?" · Телефон сохранил +15 мин":state.equals("declined")?" · Запрос отклонён":""):"");
    }
    private LinearLayout thread,composer,invitePanel,bubbles;
    private ScrollView settingsScroll,messagesScroll;
    private TextView header,details;
    private Button options;
    private String rendered;
    private boolean settingsOpen,waiting;
    private LinearLayout column(){LinearLayout col=new LinearLayout(this);col.setOrientation(1);return col;}
    private void mode(boolean accepted,boolean closed){
        conversationVisibility(accepted && !closed);
        waiting=!accepted&&!closed&&!invite.isEmpty();
        invitePanel.setVisibility(waiting&&!settingsOpen?0:8);
        int visibility=accepted&&!settingsOpen?0:8;if(thread.getVisibility()!=visibility)thread.setVisibility(visibility);
        if(composer.getVisibility()!=visibility)composer.setVisibility(visibility);
        settingsScroll.setVisibility(settingsOpen?0:8);
        header.setText(settingsOpen?tr("Настройки чата"):waiting?contacts.getString("invitationTitle."+room,tr("Приглашение")):display(room));
        options.setVisibility(waiting&&!settingsOpen?8:0);options.setText(settingsOpen?"×":waiting && nativeNavigation()?"":"⋮");options.setContentDescription(settingsOpen?"Закрыть настройки":"Настройки чата");
    }
    private void conversation(){
        screen="chat";taskDraft=null;createButton=null;handler.removeCallbacks(poll);afterRead=null;settingsOpen=false;rendered=null;
        page=column();section=page;page.setPadding(dp(16),dp(12),dp(16),dp(8));page.setBackgroundColor(tone("#E3F2FE","#FFF7FA","#23262A"));setContentView(page);
        LinearLayout toolbar=new LinearLayout(this);toolbar.setGravity(android.view.Gravity.CENTER_VERTICAL);page.addView(toolbar);
        section=toolbar;
        header=label(display(room));header.setTextSize(20);header.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        header.setLayoutParams(new LinearLayout.LayoutParams(0,-2,1));
        options=button("⋮",()->{settingsOpen=!settingsOpen;mode(contacts.getBoolean("accepted."+room,invite.isEmpty()),contacts.getBoolean("closed."+room,false));});
        options.setLayoutParams(new LinearLayout.LayoutParams(dp(48),dp(48)));options.setTextSize(22);options.setPadding(0,0,0,0);
        options.setBackgroundColor(0);options.setTextColor(tone("#165DA8","#AC4676","#BEDDF7"));section=page;
        android.view.View top=roomHeader(header,options,this::onBackPressed);
        if(top!=null){toolbar.removeAllViews();toolbar.addView(top,-1,-2);}
        status=label("");status.setAccessibilityLiveRegion(1);
        invitePanel=column();page.addView(invitePanel);section=invitePanel;
        if(!invite.isEmpty() && !contacts.getBoolean("cmRoom."+room,false)){
            label("Отправьте код участнику. Во вкладке «Чат» он сможет ввести код и посмотреть условия.");
            TextView codeText=label(contact("code.",room).isEmpty()?room+"/"+invite:contact("code.",room));
            codeText.setGravity(17);codeText.setPadding(0,dp(20),0,dp(20));codeText.setTextSize(21);codeText.setTextIsSelectable(true);codeText.setTag("code");
            button(tr("Отправить код"),()->shareCode(codeText.getText().toString())).setTag("share");
            Button copy=button(tr("Скопировать"),()->copyCode(codeText.getText()));
            copy.setBackgroundColor(0);copy.setTextColor(tone("#165DA8","#AC4676","#BEDDF7"));copy.setTag("copy");
        }
        thread=column();page.addView(thread,new LinearLayout.LayoutParams(-1,0,1));
        android.view.View history=messageList(this);nativeHistory=history!=null;
        if(nativeHistory)thread.addView(history,-1,-1);
        else {messagesScroll=new ScrollView(this);thread.addView(messagesScroll,-1,-1);
            bubbles=column();messagesScroll.addView(bubbles);}
        settingsScroll=new ScrollView(this);page.addView(settingsScroll,new LinearLayout.LayoutParams(-1,0,1));
        section=column();settingsScroll.addView(section);LinearLayout menu=section;details=label("");
        if(!invite.isEmpty())button("Моё имя в этом чате",()->{
            EditText name=new EditText(this);name.setSingleLine(true);name.setText(contact("author.",room));
            name.setFilters(new android.text.InputFilter[]{new android.text.InputFilter.LengthFilter(50)});
            new AlertDialog.Builder(this).setTitle("Имя автора").setView(name).setNegativeButton(tr("Отмена"),null)
                .setPositiveButton(tr("Сохранить"),(d,w)->{String value=name.getText().toString().trim();
                    if(value.isEmpty()){feedback("Введите имя");return;}
                    call("rename",json("name",value),token,r->update(r));
                }).show();
        });
        Button rules=button("Совместные задания",()->startActivity(new Intent(this,RuleActivity.class)));rules.setText(invite.isEmpty()?"О задании":"Дать задание собеседнику");rules.setTag("rules");rules.setVisibility(8);
        button("Разрешить учёт времени",()->new AlertDialog.Builder(this).setMessage("Conmi использует статистику Android, чтобы считать время выбранных приложений.")
            .setNegativeButton("Позже",null).setPositiveButton("Открыть настройки",(d,w)->startActivity(new Intent(android.provider.Settings.ACTION_USAGE_ACCESS_SETTINGS))).show()).setTag("usageGrant");
        button("Включить службу лимитов",()->new AlertDialog.Builder(this).setMessage("Служба Conmi возвращает вас домой, когда вы открываете приложение с действующей блокировкой.")
            .setNegativeButton("Позже",null).setPositiveButton("Открыть настройки",(d,w)->startActivity(new Intent(android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS))).show()).setTag("serviceGrant");
        page.findViewWithTag("usageGrant").setVisibility(8);page.findViewWithTag("serviceGrant").setVisibility(8);
        extraStatus=label("");
        ask=button("Попросить ещё 15 минут",()->extra("extraAsk",""));
        yes=button("Дать 15 минут",()->extra("extraDecide","approved"));
        no=button(tr("Отклонить"),()->extra("extraDecide","declined"));
        extraControls(null);
        composer=new LinearLayout(this);composer.setGravity(android.view.Gravity.BOTTOM);page.addView(composer);section=composer;
        pickButton("file."+room);picker.setLayoutParams(new LinearLayout.LayoutParams(dp(48),dp(48)));picker.setText(pref(mediaKey).isEmpty()?"+":"✓");picker.setContentDescription(tr("Прикрепить фото или видео"));
        input=field(tr("Написать сообщение…"));input.setSingleLine(true);input.setTextColor(tone("#10283D","#321833","#FFFFFF"));input.setHintTextColor(tone("#4B6071","#634C60","#CCD5DD"));input.setImeOptions(android.view.inputmethod.EditorInfo.IME_ACTION_SEND);
        input.setBackground(surface(tone("#FFFFFF","#FFFCFD","#38414A"),20));input.setFocusableInTouchMode(true);
        draftText=prefs.getString("draftText"+room,"");draftId=prefs.getString("draftId"+room,"");input.setText(draftText);send=button(tr("Отправить"),()->{
            String s=input.getText().toString().trim();
            String file=pref("file."+room);
            if((s.isEmpty()&&file.isEmpty()) || s.length()>500){status.setText("Введите от 1 до 500 символов");return;}
            if(busy){
                if("read".equals(inFlight))afterRead=()->send.performClick();else feedback("Дождитесь завершения отправки");
                return;
            }
            if(!s.equals(draftText)||!file.equals(pref("draftFile"+room))||draftId.isEmpty()){prefs.edit().putString("draftFile"+room,file).apply();draftText=s;draftId=random();prefs.edit().putString("draftText"+room,s).putString("draftId"+room,draftId).apply();}
            JSONObject payload=json("text",s.isEmpty()?"Вложение":s,"id",draftId);if(!file.isEmpty())try{payload.put("localFile",file);}catch(JSONException ignored){}
            call("send",payload,token,r->{prefs.edit().remove("file."+room).apply();picker.setText("+");if(input.getText().toString().trim().equals(s))input.setText("");draftText=null;prefs.edit().remove("draftText"+room).remove("draftId"+room).apply();update(r);});
        });send.setEnabled(contacts.getBoolean("accepted."+room,invite.isEmpty()));
        input.setLayoutParams(new LinearLayout.LayoutParams(0,-2,1));input.setOnEditorActionListener((v,id,event)->{if(id==android.view.inputmethod.EditorInfo.IME_ACTION_SEND){send.performClick();return true;}return false;});
        send.setText("↑");send.setContentDescription("Отправить сообщение");send.setLayoutParams(new LinearLayout.LayoutParams(dp(52),dp(48)));
        android.view.View editor=chatComposer(input,picker,send);
        if(editor!=null){composer.removeAllViews();composer.addView(editor,-1,-2);}
        section=menu;
        if("host".equals(Dashboard.role(this)))button("К списку собеседников",()->home());
        // Добровольный выход оставлен, но если настройки закрыты PIN, без PIN им
        // не воспользоваться. Раньше так снимали совместное правило в обход PIN-защиты.
        button(tr("Завершить на этом телефоне"),()->new AlertDialog.Builder(this).setMessage("Убрать эту переписку и связанное с ней ограничение с телефона?")
            .setNegativeButton(tr("Отмена"),null).setPositiveButton(tr("Завершить"),(d,w)->PinGuard.ask(this,"PIN для завершения",()->{
                if(room.equals(pref("guestRoom"))){
                    getSharedPreferences("budget",0).edit().remove("rule").apply();
                    PauseNetwork.setWanted(this,false);
                    stopService(new Intent(this,PauseNetwork.class));prefs.edit().remove("guestRoom").apply();
                }
                if(contacts.getBoolean("cmRoom."+room,false))contacts.edit().putBoolean("ended."+room,true).apply();
                contacts.edit().remove("invite."+room).remove("name."+room).remove("note."+room).remove("invitationTitle."+room).remove("accepted."+room).remove("code."+room).apply();
                prefs.edit().remove("room").remove("invite").remove("draftText"+room).remove("draftId"+room).apply();home();
            })).show());
        section=page;
        mode(contacts.getBoolean("accepted."+room,invite.isEmpty()),contacts.getBoolean("closed."+room,false));
    }
    private void update(JSONObject r){
        boolean accepted=r.optBoolean("accepted"),closed=r.optBoolean("declined");
        if(!invite.isEmpty())remember("author.",room,r.optString("author"));
        String peer=r.optString(invite.isEmpty()?"author":"guestName");
        if(!peer.isEmpty())remember("name.",room,peer);
        contacts.edit().putBoolean("closed."+room,closed).apply();
        contacts.edit().putBoolean("accepted."+room,accepted).apply();
        if(!invite.isEmpty() && !contacts.getBoolean("cmRoom."+room,false)){
            TextView codeView=(TextView)page.findViewWithTag("code");String value=r.optString("code");
            if(!value.isEmpty()){remember("code.",room,value);codeView.setText(value);}
            codeView.setVisibility(accepted||closed?8:0);page.findViewWithTag("copy").setVisibility(accepted||closed?8:0);
        }
        JSONObject current=r.optJSONObject("rule");
        if(!invite.isEmpty() && r.has("rule"))remember("rule.",room,current==null?"{}":current.toString());
        boolean restricted=invite.isEmpty() && current!=null && "accepted".equals(current.optString("state"))
            && current.optLong("until")>TrustedClock.now(this) && RuleSet.find(current,"apps","block","device").has("kind");
        page.findViewWithTag("usageGrant").setVisibility(restricted&&!"block".equals(current.optString("kind"))&&!Budget.allowed(this)?0:8);
        page.findViewWithTag("serviceGrant").setVisibility(restricted&&!LimitActivity.service(this)?0:8);
        extraControls(current);
        if(invite.isEmpty() && r.has("rule")){
            JSONObject active=r.optJSONObject("rule");
            boolean stored=getSharedPreferences("budget",0).edit().putString("rule",active==null?"{}":active.toString()).commit();
            JSONObject x=active==null?null:active.optJSONObject("extra");
            if(stored && x!=null && "approved".equals(x.optString("state")) && x.optLong("end")>TrustedClock.now(this))extra("extraAck","");
        }
        details.setText(r.optString("task"));
        status.setText(closed?tr("Приглашение отклонено"):"");
        mode(accepted,closed);
        android.view.View share=page.findViewWithTag("share");
        if(share!=null)share.setVisibility(accepted||closed?8:0);
        page.findViewWithTag("rules").setVisibility(accepted?0:8);send.setEnabled(accepted);input.setEnabled(accepted);
        JSONArray list=r.optJSONArray("messages");
        String signature=list==null?"":list.toString();
        if(signature.equals(rendered))return;
        if(nativeHistory){rendered=signature;messageListChanged(list,!invite.isEmpty());return;}
        boolean follow=rendered==null||!messagesScroll.canScrollVertically(1);
        rendered=signature;bubbles.removeAllViews();
        if(list==null||list.length()==0){TextView empty=new TextView(this);empty.setText(tr("Пока нет сообщений"));empty.setGravity(17);empty.setPadding(0,dp(20),0,0);bubbles.addView(empty);}
        if(list!=null)for(int i=0;i<list.length();i++){
            JSONObject m=list.optJSONObject(i);boolean own=m.optBoolean("owner")==!invite.isEmpty();
            TextView bubble=new TextView(this);bubble.setText(m.optString("text"));bubble.setTextSize(16);bubble.setTextIsSelectable(true);
            JSONObject file=m.optJSONObject("attachment");if(file!=null){bubble.setText(m.optString("text")+"\n"+(file.optString("mime").startsWith("video")?"▶ Открыть видео":"▧ Открыть фото"));bubble.setTextIsSelectable(false);bubble.setOnClickListener(v->viewFile(file));}
            bubble.setMaxWidth((int)(getResources().getDisplayMetrics().widthPixels*.76));bubble.setPadding(dp(14),dp(9),dp(14),dp(9));
            bubble.setBackground(surface(own?tone("#BBDFFF","#AC4676","#BEDDF7"):tone("#FFFFFF","#FFFCFD","#34383E"),16));
            bubble.setTextColor(own?tone("#153A60","#FFFFFF","#122D34"):tone("#183047","#371D37","#FFFFFF"));
            LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-2,-2);lp.topMargin=dp(6);lp.gravity=own?5:3;bubbles.addView(bubble,lp);
        }
        if(follow)messagesScroll.post(()->messagesScroll.scrollTo(0,bubbles.getHeight()));
    }
    interface Done {void run(JSONObject r);}
    private void call(String action,JSONObject data,String key,Done done){
        if(busy){feedback("Дождитесь ответа сервера");return;}
        busy=true;inFlight=action;String target=room, originScreen=screen;
        if(!action.equals("read"))status.setText("Связываемся с сервером…");
        network.execute(()->{
            HttpURLConnection c=null;JSONObject result=null;int http=0;
            try{
                if(data.has("localFile")){String uri=data.getString("localFile");data.remove("localFile");
                    try{data.put("file",fileData(uri));}catch(Exception e){http=413;throw e;}}
                c=(HttpURLConnection)new URL(base+(action.startsWith("enrollment/")?"/"+action:action.equals("resolve")?"/invites/resolve":"/"+target+"/"+action)).openConnection();
                c.setConnectTimeout(10000);c.setReadTimeout(10000);c.setInstanceFollowRedirects(false);
                c.setRequestMethod("POST");c.setDoOutput(true);if(!key.isEmpty())c.setRequestProperty("Authorization","Bearer "+key);
                c.setRequestProperty("Content-Type","application/json");
                try(OutputStream o=c.getOutputStream()){o.write(data.toString().getBytes("UTF-8"));}
                http=c.getResponseCode();
                // Каждый ответ сервера уточняет доверенные часы (заголовок Date, HTTPS).
                TrustedClock.sync(this,c.getDate());
                try(BufferedReader b=new BufferedReader(new InputStreamReader(c.getInputStream(),"UTF-8"))){
                    StringBuilder s=new StringBuilder();String line;while((line=b.readLine())!=null)s.append(line);result=new JSONObject(s.toString());
                }
            }catch(Exception ignored){}finally{if(c!=null)c.disconnect();}
            JSONObject reply=result;int code=http;
            runOnUiThread(()->{busy=false;if(isDestroyed()||isFinishing()||!screen.equals(originScreen)||(!action.equals("resolve")&&!target.equals(room)))return;
                if(reply!=null)done.run(reply);else {if(action.equals("accept")&&code==0){home();}if(action.equals("accept")&&code>=400&&code<500)prefs.edit().remove("joining").remove("joinData").remove("joiningCode").apply();if(action.equals("create") && createButton!=null)createButton.setText(tr("Повторить"));if(action.equals("read"))status.setText(tr("Нет связи с чатом. Повторяем подключение…"));else feedback(code==400 && action.equals("create") && data.optJSONObject("plan")!=null && "bundle".equals(data.optJSONObject("plan").optString("kind"))?tr("Сервер не принял набор условий. Проверьте версию сервера."):code==429?"Слишком много запросов. Подождите немного и повторите.":code==413?"Вложение недоступно. Выберите JPG, PNG, WebP или MP4 до 3 МБ.":code==403 || code==404?"Приглашение недоступно. Проверьте код или попросите новую ссылку.":code==409?"Задание уже изменилось. Обновите экран.":"Нет связи с сервером. Проверьте интернет и повторите.");}
                Runnable pending=afterRead;afterRead=null;if(pending!=null && visible)pending.run();
            });
        });
    }
    private void startPolling(){handler.removeCallbacks(poll);if(screen.equals("chat")&&!room.isEmpty())handler.post(poll);}
    protected void onResume(){super.onResume();visible=true;startPolling();}
    protected void onPause(){if(taskDraft!=null)prefs.edit().putString("taskDraft",taskDraft.getText().toString()).apply();visible=false;handler.removeCallbacks(poll);super.onPause();}
    protected void onDestroy(){network.shutdownNow();directory.shutdownNow();super.onDestroy();}
}



