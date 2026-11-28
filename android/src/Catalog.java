package com.example.kletb;

import android.content.*;
import android.content.pm.*;
import android.graphics.*;
import android.graphics.drawable.Drawable;
import android.net.Uri;
import android.provider.Settings;
import android.telecom.TelecomManager;
import android.util.Base64;
import org.json.*;
import java.util.*;
import java.io.ByteArrayOutputStream;

final class Catalog {
    static boolean eligible(Context c,String pkg) {
        return pkg!=null && !reserved(c).contains(pkg) && !critical(pkg) && c.getPackageManager().getLaunchIntentForPackage(pkg)!=null;
    }
    private static boolean critical(String pkg){
        return pkg.matches("com\\.android\\.(systemui|phone|incallui|emergency|settings|permissioncontroller|packageinstaller)(\\..*)?");
    }
    private static Set<String> reserved(Context c){
        Set<String> excluded=new HashSet<>();
        excluded.add(c.getPackageName());excluded.add("android");
        TelecomManager tel=(TelecomManager)c.getSystemService(Context.TELECOM_SERVICE);
        if(tel!=null){excluded.add(tel.getDefaultDialerPackage());excluded.add(tel.getSystemDialerPackage());}
        Intent[] reserved={new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME),
            new Intent(Settings.ACTION_SETTINGS),new Intent(Intent.ACTION_DIAL,Uri.parse("tel:112"))};
        for(Intent intent:reserved)for(ResolveInfo r:c.getPackageManager().queryIntentActivities(intent,0))
            excluded.add(r.activityInfo.packageName);
        return excluded;
    }
    static JSONArray scan(Context c,boolean icons)throws JSONException {
        return scan(c,icons,false);
    }
    static JSONArray scan(Context c,boolean icons,boolean invitationCategories)throws JSONException {
        PackageManager pm=c.getPackageManager();
        Set<String> browsers=new HashSet<>();
        Intent web=new Intent(Intent.ACTION_VIEW,Uri.parse("https://example.org")).addCategory(Intent.CATEGORY_BROWSABLE);
        for(ResolveInfo r:pm.queryIntentActivities(web,0)) browsers.add(r.activityInfo.packageName);
        Map<String,JSONObject> found=new TreeMap<>();Set<String> excluded=reserved(c);
        for(ResolveInfo r:pm.queryIntentActivities(new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER),0)){
            ApplicationInfo a=r.activityInfo.applicationInfo;String id=a.packageName;
            if(found.containsKey(id)||excluded.contains(id)||critical(id))continue;
            String group="Другие";
            if(id.matches("org.telegram.*|com.discord|org.thoughtcrime.securesms|com.whatsapp.*"))group="Мессенджеры";
            else if(browsers.contains(id))group="Браузеры";
            else if(id.equals("com.google.android.youtube"))group="Видео";
            else if(android.os.Build.VERSION.SDK_INT>=26){
                if(a.category==ApplicationInfo.CATEGORY_GAME)group="Игры";
                if(a.category==ApplicationInfo.CATEGORY_SOCIAL)group="Соцсети";
                if(a.category==ApplicationInfo.CATEGORY_VIDEO)group="Видео";
            }
            if(invitationCategories){
                if(java.util.Arrays.asList("com.amazon.mShop.android.shopping","com.ebay.mobile","com.alibaba.aliexpresshd",
                        "ru.ozon.app.android","com.wildberries.ru","ru.beru.android").contains(id))group="Шопинг";
                else if("Видео".equals(group) || android.os.Build.VERSION.SDK_INT>=26 &&
                    (a.category==ApplicationInfo.CATEGORY_AUDIO || a.category==ApplicationInfo.CATEGORY_IMAGE))group="Медиа";
            }
            String name=r.loadLabel(pm).toString();
            JSONObject item=new JSONObject().put("id",id).put("name",name.substring(0,Math.min(100,name.length()))).put("group",group);
            if(icons){
                Drawable d=r.loadIcon(pm);Bitmap b=Bitmap.createBitmap(48,48,Bitmap.Config.ARGB_8888);
                d.setBounds(0,0,48,48);d.draw(new Canvas(b));ByteArrayOutputStream out=new ByteArrayOutputStream();
                b.compress(Bitmap.CompressFormat.PNG,100,out);item.put("icon","data:image/png;base64,"+Base64.encodeToString(out.toByteArray(),Base64.NO_WRAP));b.recycle();
            }
            found.put(id,item);
        }
        return new JSONArray(new ArrayList<>(found.values()));
    }
}
