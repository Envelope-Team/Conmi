package com.example.kletb;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;
import android.provider.Settings;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Calendar;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * «Доверенные» часы для всех проверок ограничений.
 *
 * Зачем: раньше сроки правил (rule.until), ночное расписание, границы суток и
 * защита редактора лимитов сравнивались с System.currentTimeMillis(). Это время
 * пользователь меняет в настройках Android за пару секунд: перевёл часы вперёд,
 * и правило «истекло», VPN-пауза остановилась, дневной учёт обнулился.
 *
 * Как работает:
 *  1. Храним «якорь»: пару (настенное время, SystemClock.elapsedRealtime()).
 *     elapsedRealtime — монотонный счётчик с момента загрузки. Пользователь
 *     не может его изменить, и смена системного времени на него не влияет.
 *  2. Пока устройство не перезагружалось, текущее время = якорь + сколько
 *     прошло по elapsedRealtime. Системные часы при этом вообще не читаются.
 *  3. Самый точный якорь — время сервера (заголовок HTTP Date из ответа по
 *     HTTPS). Каждый успешный ответ api.pleta.org переставляет якорь через sync().
 *  4. После перезагрузки elapsedRealtime начинается с нуля и старый якорь
 *     теряет смысл. Тогда берём НИЖНЮЮ оценку: последнее известное доверенное
 *     время (floor) + время с момента загрузки. Реальное время не может быть
 *     меньше этой оценки. Сколько телефон пролежал выключенным, мы не знаем,
 *     поэтому до первой синхронизации с сервером правила могут действовать
 *     чуть дольше, но никогда не заканчиваются раньше. Это осознанный выбор:
 *     при сомнении ограничение сохраняется (fail closed).
 *  5. Самый первый запуск: другой опоры нет, поэтому берём системное время.
 *     Ошибку исправит первая же синхронизация с сервером.
 */
final class TrustedClock {
    private TrustedClock() {}

    /** Имя отдельного файла настроек, чтобы не смешивать с правилами. */
    private static final String FILE = "trustedClock";
    /** floor сохраняем на диск не чаще раза в минуту: это нижняя граница после перезагрузки. */
    private static final long FLOOR_STEP = 60_000L;
    /** Расхождение меньше двух минут (обычная NTP-коррекция) считаем отсутствием подмены. */
    static final long TOLERANCE = 120_000L;
    /** Повторная синхронизация в фоне: не чаще раза в 2 минуты при ошибках... */
    private static final long RETRY = 120_000L;
    /** ...и не чаще раза в 6 часов, если время уже подтверждено сервером в этом процессе. */
    private static final long REFRESH = 6 * 3_600_000L;

    private static final ExecutorService network = Executors.newSingleThreadExecutor();
    /** elapsedRealtime последней удачной синхронизации в этом процессе (Long.MIN_VALUE — не было). */
    private static long syncedAt = Long.MIN_VALUE;
    private static long attemptAt = Long.MIN_VALUE;

    private static SharedPreferences prefs(Context c) {
        return c.getApplicationContext().getSharedPreferences(FILE, Context.MODE_PRIVATE);
    }

    /**
     * Номер загрузки устройства (Settings.Global.BOOT_COUNT, есть с API 24).
     * По нему надёжно видно, что после сохранения якоря была перезагрузка.
     * Если прошивка его не отдаёт, возвращаем -1 и проверяем только elapsedRealtime.
     */
    private static int bootCount(Context c) {
        try {
            return Settings.Global.getInt(c.getContentResolver(), Settings.Global.BOOT_COUNT, -1);
        } catch (Exception e) {
            return -1;
        }
    }

    /** Текущее доверенное время в миллисекундах Unix. Потокобезопасно. */
    static synchronized long now(Context c) {
        SharedPreferences p = prefs(c);
        long elapsed = SystemClock.elapsedRealtime();
        int boot = bootCount(c);

        if (!p.contains("anchorWall")) {
            // Первый запуск: опереться не на что, кроме системных часов.
            long wall = System.currentTimeMillis();
            anchor(p, wall, elapsed, boot, wall);
            return wall;
        }

        long anchorWall = p.getLong("anchorWall", 0);
        long anchorElapsed = p.getLong("anchorElapsed", 0);
        int anchorBoot = p.getInt("anchorBoot", -1);
        long floor = p.getLong("floor", anchorWall);

        // Та же загрузка, если номер загрузки совпал (или неизвестен) и
        // монотонный счётчик не «откатился» назад.
        boolean sameBoot = elapsed >= anchorElapsed && (boot < 0 || anchorBoot < 0 || boot == anchorBoot);

        long trusted;
        if (sameBoot) {
            trusted = anchorWall + (elapsed - anchorElapsed);
        } else {
            // Была перезагрузка: нижняя оценка = последнее известное время + время с загрузки.
            trusted = floor + elapsed;
            anchor(p, trusted, elapsed, boot, trusted);
            return trusted;
        }

        // Время не может идти назад относительно сохранённой нижней границы.
        if (trusted < floor) trusted = floor;
        if (trusted - floor >= FLOOR_STEP) p.edit().putLong("floor", trusted).apply();
        return trusted;
    }

    /**
     * Принять время сервера (HttpURLConnection.getDate()). Вызывается после каждого
     * ответа api.pleta.org. Сервер считается источником истины: он доступен только
     * по HTTPS, и пользователь не может подменить его время без MITM.
     * @param serverMillis значение заголовка Date; 0, если заголовка нет.
     */
    static synchronized void sync(Context c, long serverMillis) {
        // Отбрасываем явный мусор: отсутствующий заголовок или дату раньше 2024 года.
        if (serverMillis < 1_704_067_200_000L) return;
        long elapsed = SystemClock.elapsedRealtime();
        // Чат опрашивает сервер каждые 5 секунд. Если наш прогноз совпадает с сервером
        // (заголовок Date точен до секунды, отсюда допуск 2 с) и недавно уже была
        // синхронизация, на диск не пишем: только отмечаем, что время подтверждено.
        SharedPreferences p = prefs(c);
        if (p.contains("anchorWall") && syncedAt != Long.MIN_VALUE && elapsed - syncedAt < 600_000L
                && Math.abs(now(c) - serverMillis) < 2000) {
            syncedAt = elapsed;
            return;
        }
        anchor(p, serverMillis, elapsed, bootCount(c), serverMillis);
        syncedAt = elapsed;
    }

    /**
     * Фоновая синхронизация через GET /healthz. Вызывается там, где точное время
     * важно (сработало ограничение, идёт VPN-пауза, открыт главный экран).
     * Частота ограничена (RETRY/REFRESH), чтобы не нагружать сеть и сервер.
     * Сам Conmi исключён из VPN-паузы, поэтому запрос проходит и во время паузы.
     */
    static void syncAsync(Context context) {
        final Context c = context.getApplicationContext();
        long elapsed = SystemClock.elapsedRealtime();
        synchronized (TrustedClock.class) {
            if (syncedAt != Long.MIN_VALUE && elapsed - syncedAt < REFRESH) return;
            if (attemptAt != Long.MIN_VALUE && elapsed - attemptAt < RETRY) return;
            attemptAt = elapsed;
        }
        network.execute(() -> {
            HttpURLConnection conn = null;
            try {
                String base = c.getSharedPreferences("taskChat", Context.MODE_PRIVATE).getString("base", "https://api.pleta.org");
                // Синхронизируемся только по HTTPS: время по открытому HTTP можно подделать.
                if (!base.startsWith("https://")) return;
                conn = (HttpURLConnection) new URL(base + "/healthz").openConnection();
                conn.setConnectTimeout(8000);
                conn.setReadTimeout(8000);
                conn.setInstanceFollowRedirects(false);
                if (conn.getResponseCode() == 200) sync(c, conn.getDate());
            } catch (Exception ignored) {
                // Нет сети: остаёмся на монотонной/нижней оценке, повторим позже.
            } finally {
                if (conn != null) conn.disconnect();
            }
        });
    }

    /** Calendar, выставленный на доверенное время (для расписаний и границ суток). */
    static Calendar calendar(Context c) {
        Calendar cal = Calendar.getInstance();
        cal.setTimeInMillis(now(c));
        return cal;
    }

    /**
     * Разница «системные часы минус доверенное время». Нужна Budget: события
     * UsageStatsManager помечены системным временем, и при подмене часов
     * интервал запроса приходится сдвигать. Малые расхождения обнуляем.
     */
    static long skew(Context c) {
        long skew = System.currentTimeMillis() - now(c);
        return Math.abs(skew) < TOLERANCE ? 0 : skew;
    }

    private static void anchor(SharedPreferences p, long wall, long elapsed, int boot, long floor) {
        // commit(), а не apply(): якорь должен пережить внезапное завершение процесса.
        p.edit().putLong("anchorWall", wall).putLong("anchorElapsed", elapsed)
            .putInt("anchorBoot", boot).putLong("floor", floor).commit();
    }
}
