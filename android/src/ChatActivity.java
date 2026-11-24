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
        mediaKey=key;picker=button("Прикрепить фото / видео",()->{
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
    private void viewFile(JSONObject file){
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
    private String display(String id){String name=contact("name.",id);return name.isEmpty()? "Собеседник · "+id.substring(0,4):name;}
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
        home();
        if(!pref("joining").isEmpty()){
            room=pref("joining");invite=pref("joiningCode");resumeJoin();
        }else if(getIntent().getData()!=null)acceptForm(getIntent().getData().toString());
        else if(getIntent().getBooleanExtra("openChat",false)&&!pref("guestRoom").isEmpty())openRoom(pref("guestRoom"));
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
            if(acceptedRule!=null&&java.util.Arrays.asList("device","block","apps").contains(acceptedRule.optString("kind"))&&!LimitActivity.service(this)){
                new AlertDialog.Builder(this).setTitle("Включить лимиты на телефоне").setMessage("Служба Conmi нужна для ограничения приложений. Выберите Conmi в специальных возможностях Android.")
                    .setNegativeButton("Позже",null).setPositiveButton("Открыть настройки",(d,w)->startActivity(new Intent(android.provider.Settings.ACTION_ACCESSIBILITY_SETTINGS))).show();
            }
        });
    }
    private LinearLayout section;
    private int dp(int n){return Math.round(n*getResources().getDisplayMetrics().density);}
    private int tone(String ice,String plum,String dark){
        String t=Appearance.current(this);
        return android.graphics.Color.parseColor(t.equals("graphite")?dark:t.equals("plum")?plum:ice);
    }
    private android.graphics.drawable.GradientDrawable surface(int color,int radius){
        android.graphics.drawable.GradientDrawable d=new android.graphics.drawable.GradientDrawable();
        d.setColor(color); d.setCornerRadius(dp(radius));return d;
    }
    private void page(String title) {
        taskDraft=null;createButton=null;handler.removeCallbacks(poll);afterRead=null;
        ScrollView scroll=new ScrollView(this);
        scroll.setBackgroundColor(tone("#E3F2FE","#F5EEE9","#23262A"));
        page=new LinearLayout(this);page.setOrientation(1);section=page;
        page.setPadding(dp(18),dp(24),dp(18),dp(24));scroll.addView(page);setContentView(scroll);
        TextView heading=label(title);heading.setTextSize(28);heading.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        status=label("");status.setAccessibilityLiveRegion(1);
    }
    private void card(String title){
        section=new LinearLayout(this);section.setOrientation(1);section.setPadding(dp(16),dp(16),dp(16),dp(12));
        section.setBackground(surface(tone("#F7FBFF","#FFF9F5","#34383E"),20));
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
        b.setBackground(surface(tone("#165DA8","#783D74","#A1EDF5"),14));b.setTextColor(tone("#FFFFFF","#FFFFFF","#122D34"));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=dp(10);section.addView(b,lp);b.setOnClickListener(v->click.run());return b;
    }
    private void feedback(String message){
        status.setText(message);
        Toast.makeText(this,message,Toast.LENGTH_LONG).show();
    }
    private void home(){
        screen="hub";page("Задания");
        if(!pref("joining").isEmpty())button("Повторить принятие",()->{
            if(busy){feedback("Дождитесь ответа сервера");return;}
            room=pref("joining");invite=pref("joiningCode");resumeJoin();
        });
        button("Дать задание",()->compose());
        button("Принять задание",()->acceptForm(""));
        card("Мои собеседники");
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
            for(Button item:new Button[]{chat,edit}){item.setBackground(surface(0xff134c91,18));item.setTextColor(-1);item.setElevation(0);}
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
            if(conn.getResponseCode()==200)TrustedClock.sync(this,conn.getDate());
            try(BufferedReader reader=new BufferedReader(new InputStreamReader(conn.getInputStream(),"UTF-8"))){
                JSONObject data=new JSONObject(reader.readLine());
                runOnUiThread(()->{
                    if(isDestroyed()||!screen.equals("hub")||generation!=directoryGeneration)return;
                    String name=data.optString("name");if(!name.isEmpty())remember("name.",id,name);
                    boolean accepted=data.optBoolean("accepted");
                    contacts.edit().putBoolean("accepted."+id,accepted).apply();
                    row.setText(accepted?display(id):data.optBoolean("declined")?"Приглашение отклонено":"Ожидает принятия · "+id.substring(0,4));
                });
            }
        }catch(Exception ignored){}finally{if(conn!=null)conn.disconnect();}
    }
    private void note(String id){
        EditText edit=new EditText(this);edit.setHint("Видна только вам");edit.setText(contact("note.",id));
        edit.setFilters(new android.text.InputFilter[]{new android.text.InputFilter.LengthFilter(240)});
        new AlertDialog.Builder(this).setTitle("Заметка · "+display(id)).setView(edit).setNegativeButton("Отмена",null)
            .setPositiveButton("Сохранить",(d,w)->{remember("note.",id,edit.getText().toString().trim());home();}).show();
    }
    private void openRoom(String id){selectRoom(id);conversation();startPolling();}
    private Spinner choices(String... items){
        Spinner spinner=new Spinner(this);
        ArrayAdapter<String> adapter=new ArrayAdapter<>(this,android.R.layout.simple_spinner_dropdown_item,items);
        spinner.setAdapter(adapter);section.addView(spinner);return spinner;
    }
    private TextView dayLabel;private Spinner daySpinner;
    private int taskType(Spinner kind,Spinner strategy){int i=kind.getSelectedItemPosition();return i==4?5:i==0&&strategy.getSelectedItemPosition()==1?4:i;}
    private void compose(){
        screen="compose";page("Дать задание");
        java.util.List<String> existing=new java.util.ArrayList<>();
        for(String key:contacts.getAll().keySet())if(key.startsWith("invite.")&&!contacts.getString(key,"").isEmpty()&&contacts.getBoolean("accepted."+key.substring(7),false))existing.add(key.substring(7));
        if(!existing.isEmpty())button("Выбрать существующего собеседника",()->{
            String[] names=new String[existing.size()];for(int i=0;i<names.length;i++)names[i]=display(existing.get(i));
            new AlertDialog.Builder(this).setTitle("Кому дать задание?").setItems(names,(dialog,i)->{
                selectRoom(existing.get(i));openRoom(room);startActivity(new Intent(this,RuleActivity.class));
            }).show();
        });
        card("Новое приглашение");
        EditText author=field("Ваше имя для собеседника");author.setText(pref("authorDraft"));author.setSingleLine(true);
        label("Что предложить");Spinner kind=choices("Лимит категории приложений","Ограничение интернета по времени","Ограничение времени работы телефона","Отправить сообщение","Запросить список приложений");
        Spinner strategy=choices("Дневной лимит категории","Заблокировать категорию на время");
        TextView groupTitle=label("Приложения на телефоне получателя");Spinner group=choices("Мессенджеры","Соцсети","Видео","Игры","Браузеры","Другие");
        TextView minutesTitle=label("Общий дневной лимит категории");String[] budgets=new String[56];
        for(int i=0;i<56;i++){int n=(i+1)*15;budgets[i]=(n/60>0?n/60+" ч ":"")+(n%60>0?n%60+" мин":"");}
        Spinner minutes=choices(budgets);minutes.setSelection(1);
        Button start=timeButton("Начало","23:00"), end=timeButton("Конец","07:00");
        AdapterView.OnItemSelectedListener refreshKind=new AdapterView.OnItemSelectedListener(){
            public void onNothingSelected(AdapterView<?> parent){}
            public void onItemSelected(AdapterView<?> parent,android.view.View v,int i,long id){
                i=taskType(kind,strategy);strategy.setVisibility(i==0||i==4?0:8);
                for(android.view.View item:new android.view.View[]{groupTitle,group,minutesTitle,minutes})item.setVisibility(i==0||i==4?0:8);
                minutes.setVisibility(i==0||i==2||i==4?0:8);minutesTitle.setVisibility(minutes.getVisibility());picker.setVisibility(i==3?0:8);
                minutesTitle.setText(i==2?"Дневной лимит телефона":i==4?"На сколько закрыть приложения":"Общий дневной лимит категории");
                if(dayLabel!=null){dayLabel.setVisibility(i==4||i==5?8:0);daySpinner.setVisibility(dayLabel.getVisibility());}
                start.setVisibility(i==1?0:8);end.setVisibility(start.getVisibility());
            }
        };kind.setOnItemSelectedListener(refreshKind);strategy.setOnItemSelectedListener(refreshKind);
        dayLabel=label("Срок после принятия");String[] days=new String[30];for(int i=0;i<30;i++)days[i]=(i+1)+" дн.";Spinner duration=choices(days);daySpinner=duration;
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
        createButton=button("Создать код",()->{
            if(busy){feedback("Создаём приглашение…");return;}
            String name=author.getText().toString().trim(),note=task.getText().toString().trim();
            if(name.isEmpty()||name.length()>50){author.setError("Введите имя до 50 символов");return;}
            int k=taskType(kind,strategy);
            if((k==3&&note.isEmpty()&&pref("createFile").isEmpty())||note.length()>500){task.setError("Введите текст до 500 символов");return;}
            if((k==1)&&start.getTag().equals(end.getTag())){feedback("Начало и конец должны различаться");return;}
            JSONObject p=json("kind",new String[]{"apps","internet","device","text","block","connect"}[k]);
            try{
                p.put("days",(k==4||k==5)?1:duration.getSelectedItemPosition()+1);
                if(k==0||k==4){p.put("group",group.getSelectedItem());p.put("minutes",(minutes.getSelectedItemPosition()+1)*15);}
                if(k==2)p.put("minutes",(minutes.getSelectedItemPosition()+1)*15);
                if(k==1){p.put("start",start.getTag());p.put("end",end.getTag());}
                JSONObject data=json("text",note.isEmpty()?(k==4?strategy.getSelectedItem().toString():kind.getSelectedItem().toString()):note,"author",name);data.put("plan",p);
                if(k==3&&!pref("createFile").isEmpty())data.put("localFile",pref("createFile"));
                String signature=data.toString();
                boolean retry=signature.equals(pref("pendingSignature"));
                room=retry?pref("pendingRoom"):random();invite=retry?pref("pendingInvite"):random();
                prefs.edit().putString("authorDraft",name).putString("taskDraft",note).putString("pendingSignature",signature)
                    .putString("pendingRoom",room).putString("pendingInvite",invite).apply();
                data.put("invite",invite);
                call("create",data,token,r->{
                    if(r.optString("code").isEmpty()){feedback("Обновите сервер Conmi до 0.7 и повторите.");return;}
                    prefs.edit().remove("createFile").apply();remember("code.",room,r.optString("code"));saveRoom();
                });
            }catch(JSONException e){feedback("Не удалось подготовить задание");}
        });
    }
    private Button timeButton(String title,String initial){
        Button b=button(title+" · "+initial,()->{});b.setTag(initial);
        b.setOnClickListener(v->{String[] t=b.getTag().toString().split(":");
            new TimePickerDialog(this,(picker,h,m)->{String time=String.format(java.util.Locale.ROOT,"%02d:%02d",h,m);b.setTag(time);b.setText(title+" · "+time);},Integer.parseInt(t[0]),Integer.parseInt(t[1]),true).show();});return b;
    }
    private void acceptForm(String initial){
        screen="accept";page("Принять задание");card("Приглашение");
        EditText code=field("Код CN-… или старая ссылка");code.setText(initial);
        EditText name=field("Ваше имя для автора (по желанию)");name.setSingleLine(true);name.setText(pref("myGuestName"));
        button("Посмотреть задание",()->{
            if(busy){feedback("Проверяем приглашение…");return;}
            String raw=code.getText().toString().trim(),value=Invitation.parse(raw);
            if(value.isEmpty()){code.setError("Вставьте весь код или сообщение с приглашением");return;}
            String guestName=name.getText().toString().trim();
            if(guestName.length()>50){name.setError("До 50 символов");return;}
            prefs.edit().putString("myGuestName",guestName).apply();
            if(value.startsWith("CN-")){
                call("resolve",json("code",value),"",r->{room=r.optString("room");invite=r.optString("invite");showPreview(r);});
            }else{
                String[] ids=value.split("/");room=ids[0];invite=ids[1];
                call("preview",json(),invite,r->showPreview(r));
            }
        });
    }
    private void showPreview(JSONObject r){
        if(contacts.contains("invite."+room)){feedback("Это приглашение уже есть в ваших собеседниках.");return;}
        if(!pref("guestRoom").isEmpty()&&!room.equals(pref("guestRoom"))){feedback("Сначала завершите текущее входящее задание в его чате.");return;}
        JSONObject plan=r.optJSONObject("plan");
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
        if(p!=null){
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
            .setMessage(text.toString()).setNegativeButton("Отклонить",(d,w)->call("decline",json(),invite,ignored->{home();feedback("Приглашение отклонено");}))
            .setPositiveButton("Принять",(d,w)->{try{
                JSONObject data=json("invite",invite,"name",pref("myGuestName"));data.put("confirmPlan",true);data.put("apps",apps);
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
        if(screen.equals("hub"))super.onBackPressed();else home();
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
        waiting=!accepted&&!closed&&!invite.isEmpty();
        invitePanel.setVisibility(waiting&&!settingsOpen?0:8);
        int visibility=accepted&&!settingsOpen?0:8;if(thread.getVisibility()!=visibility)thread.setVisibility(visibility);
        if(composer.getVisibility()!=visibility)composer.setVisibility(visibility);
        settingsScroll.setVisibility(settingsOpen?0:8);
        header.setText(settingsOpen?"Настройки чата":waiting?"Приглашение":display(room));
        options.setVisibility(waiting&&!settingsOpen?8:0);options.setText(settingsOpen?"Назад":"Настройки чата");
    }
    private void conversation(){
        screen="chat";taskDraft=null;createButton=null;handler.removeCallbacks(poll);afterRead=null;settingsOpen=false;rendered=null;
        page=column();section=page;page.setPadding(dp(16),dp(12),dp(16),dp(8));page.setBackgroundColor(tone("#E3F2FE","#F5EEE9","#23262A"));setContentView(page);
        header=label(display(room));header.setTextSize(24);header.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        status=label("");status.setAccessibilityLiveRegion(1);
        invitePanel=column();page.addView(invitePanel);section=invitePanel;
        if(!invite.isEmpty()){
            label("Отправьте код собеседнику. В Conmi он нажмёт «Принять задание» и вставит код.");
            TextView codeText=label(contact("code.",room).isEmpty()?room+"/"+invite:contact("code.",room));
            codeText.setGravity(17);codeText.setPadding(0,dp(20),0,dp(20));codeText.setTextSize(21);codeText.setTextIsSelectable(true);codeText.setTag("code");
            button("Отправить код",()->startActivity(Intent.createChooser(new Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_TEXT,codeText.getText().toString()),"Отправить код"))).setTag("share");
            Button copy=button("Скопировать",()->{
                ((android.content.ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("Conmi",codeText.getText()));
                Toast.makeText(this,"Код скопирован",Toast.LENGTH_SHORT).show();
            });copy.setBackgroundColor(0);copy.setTextColor(tone("#165DA8","#783D74","#A1EDF5"));copy.setTag("copy");
        }
        thread=column();page.addView(thread,new LinearLayout.LayoutParams(-1,0,1));
        messagesScroll=new ScrollView(this);thread.addView(messagesScroll,-1,-1);
        bubbles=column();messagesScroll.addView(bubbles);
        settingsScroll=new ScrollView(this);page.addView(settingsScroll,new LinearLayout.LayoutParams(-1,0,1));
        section=column();settingsScroll.addView(section);LinearLayout menu=section;details=label("");
        if(!invite.isEmpty())button("Моё имя в этом чате",()->{
            EditText name=new EditText(this);name.setSingleLine(true);name.setText(contact("author.",room));
            name.setFilters(new android.text.InputFilter[]{new android.text.InputFilter.LengthFilter(50)});
            new AlertDialog.Builder(this).setTitle("Имя автора").setView(name).setNegativeButton("Отмена",null)
                .setPositiveButton("Сохранить",(d,w)->{String value=name.getText().toString().trim();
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
        no=button("Отклонить",()->extra("extraDecide","declined"));
        extraControls(null);
        composer=new LinearLayout(this);composer.setGravity(android.view.Gravity.BOTTOM);page.addView(composer);section=composer;
        pickButton("file."+room);picker.setLayoutParams(new LinearLayout.LayoutParams(dp(48),dp(48)));picker.setText(pref(mediaKey).isEmpty()?"+":"✓");picker.setContentDescription("Прикрепить фото или видео");
        input=field("Написать сообщение…");input.setSingleLine(true);input.setTextColor(tone("#10283D","#321833","#FFFFFF"));input.setHintTextColor(tone("#4B6071","#634C60","#CCD5DD"));input.setImeOptions(android.view.inputmethod.EditorInfo.IME_ACTION_SEND);
        input.setBackground(surface(tone("#FFFFFF","#FFF9F5","#38414A"),20));input.setFocusableInTouchMode(true);
        draftText=prefs.getString("draftText"+room,"");draftId=prefs.getString("draftId"+room,"");input.setText(draftText);send=button("Отправить",()->{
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
        section=menu;
        button("К списку собеседников",()->home());
        // Добровольный выход оставлен, но если настройки закрыты PIN, без PIN им
        // не воспользоваться. Раньше так снимали совместное правило в обход PIN-защиты.
        button("Завершить на этом телефоне",()->new AlertDialog.Builder(this).setMessage("Убрать эту переписку и связанное с ней ограничение с телефона?")
            .setNegativeButton("Отмена",null).setPositiveButton("Завершить",(d,w)->PinGuard.ask(this,"PIN для завершения",()->{
                if(room.equals(pref("guestRoom"))){
                    getSharedPreferences("budget",0).edit().remove("rule").apply();
                    PauseNetwork.setWanted(this,false);
                    stopService(new Intent(this,PauseNetwork.class));prefs.edit().remove("guestRoom").apply();
                }
                contacts.edit().remove("invite."+room).remove("name."+room).remove("note."+room).remove("accepted."+room).remove("code."+room).apply();
                prefs.edit().remove("room").remove("invite").remove("draftText"+room).remove("draftId"+room).apply();home();
            })).show());
        section=page;options=button("Настройки чата",()->{settingsOpen=!settingsOpen;mode(contacts.getBoolean("accepted."+room,invite.isEmpty()),contacts.getBoolean("closed."+room,false));});
        options.setBackgroundColor(0);options.setTextColor(tone("#165DA8","#783D74","#A1EDF5"));
        mode(contacts.getBoolean("accepted."+room,invite.isEmpty()),contacts.getBoolean("closed."+room,false));
    }
    private void update(JSONObject r){
        boolean accepted=r.optBoolean("accepted"),closed=r.optBoolean("declined");
        if(!invite.isEmpty())remember("author.",room,r.optString("author"));
        String peer=r.optString(invite.isEmpty()?"author":"guestName");
        if(!peer.isEmpty())remember("name.",room,peer);
        contacts.edit().putBoolean("closed."+room,closed).apply();
        contacts.edit().putBoolean("accepted."+room,accepted).apply();
        if(!invite.isEmpty()){
            TextView codeView=(TextView)page.findViewWithTag("code");String value=r.optString("code");
            if(!value.isEmpty()){remember("code.",room,value);codeView.setText(value);}
            codeView.setVisibility(accepted||closed?8:0);page.findViewWithTag("copy").setVisibility(accepted||closed?8:0);
        }
        JSONObject current=r.optJSONObject("rule");
        boolean restricted=invite.isEmpty() && current!=null && "accepted".equals(current.optString("state"))
            && current.optLong("until")>TrustedClock.now(this) && java.util.Arrays.asList("apps","block","device").contains(current.optString("kind"));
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
        status.setText(closed?"Приглашение отклонено":"");
        mode(accepted,closed);
        android.view.View share=page.findViewWithTag("share");
        if(share!=null)share.setVisibility(accepted||closed?8:0);
        page.findViewWithTag("rules").setVisibility(accepted?0:8);send.setEnabled(accepted);input.setEnabled(accepted);
        JSONArray list=r.optJSONArray("messages");
        String signature=list==null?"":list.toString();
        if(signature.equals(rendered))return;
        boolean follow=rendered==null||!messagesScroll.canScrollVertically(1);
        rendered=signature;bubbles.removeAllViews();
        if(list==null||list.length()==0){TextView empty=new TextView(this);empty.setText("Пока нет сообщений");empty.setGravity(17);empty.setPadding(0,dp(20),0,0);bubbles.addView(empty);}
        if(list!=null)for(int i=0;i<list.length();i++){
            JSONObject m=list.optJSONObject(i);boolean own=m.optBoolean("owner")==!invite.isEmpty();
            TextView bubble=new TextView(this);bubble.setText(m.optString("text"));bubble.setTextSize(16);bubble.setTextIsSelectable(true);
            JSONObject file=m.optJSONObject("attachment");if(file!=null){bubble.setText(m.optString("text")+"\n"+(file.optString("mime").startsWith("video")?"▶ Открыть видео":"▧ Открыть фото"));bubble.setTextIsSelectable(false);bubble.setOnClickListener(v->viewFile(file));}
            bubble.setMaxWidth((int)(getResources().getDisplayMetrics().widthPixels*.76));bubble.setPadding(dp(14),dp(9),dp(14),dp(9));
            bubble.setBackground(surface(own?tone("#165DA8","#783D74","#A1EDF5"):tone("#FFFFFF","#FFF9F5","#34383E"),16));
            bubble.setTextColor(own?tone("#FFFFFF","#FFFFFF","#122D34"):tone("#183047","#371D37","#FFFFFF"));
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
                c=(HttpURLConnection)new URL(base+(action.equals("resolve")?"/invites/resolve":"/"+target+"/"+action)).openConnection();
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
                if(reply!=null)done.run(reply);else {if(action.equals("accept")&&code==0){home();}if(action.equals("accept")&&code>=400&&code<500)prefs.edit().remove("joining").remove("joinData").remove("joiningCode").apply();if(action.equals("create") && createButton!=null)createButton.setText("Повторить");if(action.equals("read"))status.setText("Нет связи с чатом. Повторяем подключение…");else feedback(code==429?"Слишком много запросов. Подождите немного и повторите.":code==413?"Вложение недоступно. Выберите JPG, PNG, WebP или MP4 до 3 МБ.":code==403 || code==404?"Приглашение недоступно. Проверьте код или попросите новую ссылку.":code==409?"Задание уже изменилось. Обновите экран.":"Нет связи с сервером. Проверьте интернет и повторите.");}
                Runnable pending=afterRead;afterRead=null;if(pending!=null && visible)pending.run();
            });
        });
    }
    private void startPolling(){handler.removeCallbacks(poll);if(screen.equals("chat")&&!room.isEmpty())handler.post(poll);}
    protected void onResume(){super.onResume();visible=true;startPolling();}
    protected void onPause(){if(taskDraft!=null)prefs.edit().putString("taskDraft",taskDraft.getText().toString()).apply();visible=false;handler.removeCallbacks(poll);super.onPause();}
    protected void onDestroy(){network.shutdownNow();directory.shutdownNow();super.onDestroy();}
}



