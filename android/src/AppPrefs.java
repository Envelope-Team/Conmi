package com.example.kletb;

import android.content.Context;
import android.content.SharedPreferences;
import java.text.SimpleDateFormat;
import java.util.Calendar;
import java.util.Date;
import java.util.Locale;

public class AppPrefs {

    private static SharedPreferences p(Context c) {
        return c.getSharedPreferences("parental", Context.MODE_PRIVATE);
    }

    public static int getLimitMin(Context c) { return p(c).getInt("limitMin", 50); }
    public static void setLimitMin(Context c, int v) { p(c).edit().putInt("limitMin", v).apply(); }

    public static int getUsedSec(Context c) { return p(c).getInt("usedSec", 0); }
    public static void setUsedSec(Context c, int v) { p(c).edit().putInt("usedSec", v).apply(); }

    public static String getDay(Context c) { return p(c).getString("day", ""); }
    public static void setDay(Context c, String v) { p(c).edit().putString("day", v).apply(); }

    public static boolean isNightOn(Context c) { return p(c).getBoolean("nightOn", false); }
    public static void setNightOn(Context c, boolean v) { p(c).edit().putBoolean("nightOn", v).apply(); }
    public static int getNightFrom(Context c) { return p(c).getInt("nightFrom", 22); }
    public static int getNightTo(Context c) { return p(c).getInt("nightTo", 7); }
    public static void setNightHours(Context c, int from, int to) {
        p(c).edit().putInt("nightFrom", from).putInt("nightTo", to).apply();
    }

    public static boolean isInternetOn(Context c) { return p(c).getBoolean("internetOn", true); }
    public static void setInternetOn(Context c, boolean v) { p(c).edit().putBoolean("internetOn", v).apply(); }

    public static boolean isAntiDelete(Context c) { return p(c).getBoolean("antiDelete", false); }
    public static void setAntiDelete(Context c, boolean v) { p(c).edit().putBoolean("antiDelete", v).apply(); }

    public static boolean isLocked(Context c) { return p(c).getBoolean("locked", false); }
    public static void setLocked(Context c, boolean v) { p(c).edit().putBoolean("locked", v).apply(); }

    // PIN больше не хранится здесь открытым текстом: хеш, проверка и
    // ограничение попыток находятся в PinGuard. Старый ключ "pin" PinGuard.migrate()
    // один раз переводит в хеш и удаляет.

    public static boolean isNightNow(Context c) {
        if (!isNightOn(c)) return false;
        // Час берём из доверенного времени (TrustedClock), а не из системных часов.
        // Иначе ночное расписание обходится переводом часов на дневное время.
        int h = TrustedClock.calendar(c).get(Calendar.HOUR_OF_DAY);
        int from = getNightFrom(c), to = getNightTo(c);
        return from < to ? (h >= from && h < to) : (h >= from || h < to);
    }

    public static String today() {
        return new SimpleDateFormat("yyyy-MM-dd", Locale.US).format(new Date());
    }

    public static int toInt(String s) {
        try { return Integer.parseInt(s.trim()); } catch (Exception e) { return -1; }
    }
}


