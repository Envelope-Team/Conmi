package com.example.kletb;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;
import android.text.InputType;
import android.util.Base64;
import android.widget.EditText;
import android.widget.Toast;
import java.security.MessageDigest;
import java.security.SecureRandom;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;

/**
 * Хранение и проверка PIN, закрывающего настройки.
 *
 * Что было не так:
 *  - PIN лежал в SharedPreferences открытым текстом (ключ "pin") и читался
 *    любым, кто получил файл настроек (root, резервная копия, перенос на другое устройство);
 *  - число попыток не ограничивалось: 4-значный PIN подбирался перебором
 *    10 000 вариантов прямо в диалоге;
 *  - сравнение через String.equals зависело от времени выполнения.
 *
 * Что сделано:
 *  - храним только PBKDF2-хеш со случайной солью (16 байт) в формате
 *    "алгоритм$итерации$соль$хеш". Сам PIN нигде не сохраняется;
 *  - после 5 ошибок подряд включается пауза: 30 с, затем 60 с, 120 с и так
 *    далее, но не больше часа. Отсчёт идёт по TrustedClock, поэтому перевод
 *    часов паузу не сокращает, а перезапуск приложения не сбрасывает счётчик;
 *  - хеши сравниваются за постоянное время (MessageDigest.isEqual);
 *  - старый открытый PIN один раз переводится в хеш (migrate).
 *
 * Важно: 4-значный PIN из-за хеширования не становится стойким к перебору
 * офлайн. Если файл уже украден, 10 000 вариантов переберут. Главную защиту
 * здесь даёт ограничение попыток в интерфейсе, а хеш не позволяет просто прочитать PIN.
 */
final class PinGuard {
    private PinGuard() {}

    /** Число итераций PBKDF2: проверка занимает доли секунды даже на старых телефонах. */
    private static final int ITERATIONS = 20_000;
    private static final int FREE_ATTEMPTS = 5;
    private static final long BASE_DELAY = 30_000L;
    private static final long MAX_DELAY = 3_600_000L;
    static final int MIN_LENGTH = 4, MAX_LENGTH = 12;

    private static SharedPreferences p(Context c) {
        return c.getSharedPreferences("parental", Context.MODE_PRIVATE);
    }

    /** Задан ли PIN (в новом формате или ещё не перенесённый старый). */
    static boolean isSet(Context c) {
        SharedPreferences p = p(c);
        return !p.getString("pinHash", "").isEmpty() || !p.getString("pin", "").isEmpty();
    }

    /** Допустимый формат: только цифры, от 4 до 12 знаков. */
    static boolean valid(String pin) {
        return pin != null && pin.length() >= MIN_LENGTH && pin.length() <= MAX_LENGTH && pin.matches("[0-9]+");
    }

    /**
     * Перевод старого открытого PIN в хеш. Вызывается в фоне при старте приложения.
     * Новый хеш записывается раньше, чем удаляется старый ключ, чтобы прерывание
     * посередине не оставило пользователя без PIN.
     */
    static synchronized void migrate(Context c) {
        SharedPreferences p = p(c);
        String plain = p.getString("pin", "");
        if (plain.isEmpty()) return;
        if (p.getString("pinHash", "").isEmpty()) p.edit().putString("pinHash", hash(plain)).commit();
        p.edit().remove("pin").commit();
    }

    /** Сохранить новый PIN. Хеширование идёт в фоне, done вызывается в UI-потоке. */
    static void setAsync(Activity a, String pin, Runnable done) {
        new Thread(() -> {
            String stored = hash(pin);
            synchronized (PinGuard.class) {
                p(a).edit().putString("pinHash", stored).remove("pin")
                    .putInt("pinFails", 0).putLong("pinBlockedUntil", 0).commit();
            }
            a.runOnUiThread(done);
        }).start();
    }

    /**
     * Спросить PIN и выполнить action, если он верен.
     * Если настройки не закрыты PIN (AppPrefs.isLocked == false), action выполняется сразу.
     */
    static void ask(Activity a, String title, Runnable action) {
        if (!AppPrefs.isLocked(a) || !isSet(a)) { action.run(); return; }
        long wait = remainingBlock(a);
        if (wait > 0) { tooMany(a, wait); return; }
        EditText input = new EditText(a);
        input.setInputType(InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_VARIATION_PASSWORD);
        new AlertDialog.Builder(a)
            .setTitle(title)
            .setView(input)
            .setPositiveButton("OK", (d, w) -> {
                String entered = input.getText().toString();
                // Пауза могла начаться, пока диалог был открыт (например, в другом окне).
                long left = remainingBlock(a);
                if (left > 0) { tooMany(a, left); return; }
                // PBKDF2 не выполняем в UI-потоке, чтобы не получить ANR на медленных телефонах.
                new Thread(() -> {
                    boolean ok = verify(a, entered);
                    a.runOnUiThread(() -> {
                        if (a.isFinishing() || a.isDestroyed()) return;
                        if (ok) { action.run(); return; }
                        long block = remainingBlock(a);
                        if (block > 0) tooMany(a, block);
                        else Toast.makeText(a, "Неверный PIN", Toast.LENGTH_SHORT).show();
                    });
                }).start();
            })
            .setNegativeButton("Отмена", null)
            .show();
    }

    /** Проверка PIN с учётом счётчика ошибок. Вызывать не из UI-потока. */
    static boolean verify(Context c, String entered) {
        // Проверку и запись счётчика делаем атомарно: два диалога подряд
        // не должны получить больше попыток, чем положено.
        synchronized (PinGuard.class) {
            migrate(c);
            SharedPreferences p = p(c);
            if (remainingBlock(c) > 0) return false;
            boolean ok = matches(p.getString("pinHash", ""), entered == null ? "" : entered);
            if (ok) {
                p.edit().putInt("pinFails", 0).putLong("pinBlockedUntil", 0).commit();
                return true;
            }
            int fails = p.getInt("pinFails", 0) + 1;
            SharedPreferences.Editor e = p.edit().putInt("pinFails", fails);
            if (fails >= FREE_ATTEMPTS) {
                // 30 с, 60 с, 120 с... удваиваем, но не дольше часа. Сдвиг ограничен, чтобы не было переполнения.
                long delay = Math.min(MAX_DELAY, BASE_DELAY << Math.min(fails - FREE_ATTEMPTS, 7));
                e.putLong("pinBlockedUntil", TrustedClock.now(c) + delay);
            }
            e.commit();
            return false;
        }
    }

    /** Сколько миллисекунд ещё действует пауза после ошибок (0, если паузы нет). */
    static long remainingBlock(Context c) {
        long until = p(c).getLong("pinBlockedUntil", 0);
        return Math.max(0, until - TrustedClock.now(c));
    }

    private static void tooMany(Context c, long millis) {
        long seconds = (millis + 999) / 1000;
        String text = seconds >= 60 ? (seconds + 59) / 60 + " мин" : seconds + " с";
        Toast.makeText(c, "Слишком много неверных попыток. Повторите через " + text, Toast.LENGTH_LONG).show();
    }

    // ---------- Хеширование ----------

    /**
     * PBKDF2WithHmacSHA256 доступен с Android 8.0 (API 26). На API 24–25 есть
     * только PBKDF2WithHmacSHA1. Для PBKDF2 он по-прежнему безопасен:
     * коллизии SHA-1 на HMAC не влияют. Алгоритм записывается в строку хеша,
     * поэтому после обновления Android старый хеш продолжит проверяться.
     */
    private static String algorithm() {
        return Build.VERSION.SDK_INT >= 26 ? "PBKDF2WithHmacSHA256" : "PBKDF2WithHmacSHA1";
    }

    static String hash(String pin) {
        byte[] salt = new byte[16];
        new SecureRandom().nextBytes(salt);
        String alg = algorithm();
        byte[] dk = derive(alg, pin, salt, ITERATIONS);
        return alg + "$" + ITERATIONS + "$" + b64(salt) + "$" + b64(dk);
    }

    private static boolean matches(String stored, String pin) {
        try {
            String[] parts = stored.split("\\$");
            if (parts.length != 4) return false;
            byte[] salt = Base64.decode(parts[2], Base64.NO_WRAP);
            byte[] expected = Base64.decode(parts[3], Base64.NO_WRAP);
            byte[] actual = derive(parts[0], pin, salt, Integer.parseInt(parts[1]));
            // Сравнение за постоянное время: по задержке нельзя узнать, сколько байтов совпало.
            return MessageDigest.isEqual(expected, actual);
        } catch (Exception e) {
            return false;
        }
    }

    private static byte[] derive(String alg, String pin, byte[] salt, int iterations) {
        PBEKeySpec spec = new PBEKeySpec(pin.toCharArray(), salt, iterations, 256);
        try {
            return SecretKeyFactory.getInstance(alg).generateSecret(spec).getEncoded();
        } catch (Exception e) {
            throw new IllegalStateException("PBKDF2 недоступен", e);
        } finally {
            spec.clearPassword();
        }
    }

    private static String b64(byte[] bytes) {
        return Base64.encodeToString(bytes, Base64.NO_WRAP);
    }
}
