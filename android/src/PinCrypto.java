package com.example.kletb;

import java.security.MessageDigest;
import java.security.SecureRandom;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.PBEKeySpec;

/**
 * Криптография и правила PIN без зависимостей от Android.
 *
 * PinGuard работает с SharedPreferences и диалогами, а здесь собрано то, от
 * чего зависит стойкость: формат хеша, PBKDF2, сравнение за постоянное время,
 * расчёт паузы после ошибок и проверка формата PIN. Всё это проверяет
 * qa/PinCheck.java на обычной JVM.
 *
 * Base64 передаётся снаружи (Codec): android.util.Base64 недоступен вне
 * Android, а java.util.Base64 появился только в Android 8 (API 26), тогда как
 * приложение поддерживает Android 7 (API 24). Оба кодека дают одинаковый
 * результат (стандартный алфавит, без переносов строк), поэтому хеш,
 * созданный в тесте, проверяется на телефоне и наоборот.
 */
final class PinCrypto {
    private PinCrypto() {}

    interface Codec {
        String encode(byte[] bytes);
        byte[] decode(String text);
    }

    /** Число итераций PBKDF2: проверка занимает доли секунды даже на старых телефонах. */
    static final int ITERATIONS = 20_000;
    static final int MIN_LENGTH = 4, MAX_LENGTH = 12;
    /** Сколько ошибок подряд допускается без паузы. */
    static final int FREE_ATTEMPTS = 5;
    static final long BASE_DELAY = 30_000L, MAX_DELAY = 3_600_000L;

    /** Допустимый формат PIN: только цифры ASCII, от 4 до 12 знаков. */
    static boolean valid(String pin) {
        if (pin == null || pin.length() < MIN_LENGTH || pin.length() > MAX_LENGTH) return false;
        for (int i = 0; i < pin.length(); i++) {
            char ch = pin.charAt(i);
            if (ch < '0' || ch > '9') return false;   // не Character.isDigit: он пропускает арабские и другие цифры
        }
        return true;
    }

    /**
     * Пауза после fails неудачных попыток подряд: 0 для первых пяти, затем
     * 30 с, 60 с, 120 с… но не больше часа. Сдвиг ограничен, чтобы не было переполнения.
     */
    static long lockoutDelay(int fails) {
        if (fails < FREE_ATTEMPTS) return 0;
        return Math.min(MAX_DELAY, BASE_DELAY << Math.min(fails - FREE_ATTEMPTS, 7));
    }

    /** Новый хеш со случайной солью 16 байт: "алгоритм$итерации$соль$хеш". */
    static String hash(String pin, String algorithm, Codec codec) {
        byte[] salt = new byte[16];
        new SecureRandom().nextBytes(salt);
        return hash(pin, salt, algorithm, ITERATIONS, codec);
    }

    static String hash(String pin, byte[] salt, String algorithm, int iterations, Codec codec) {
        byte[] dk = derive(algorithm, pin, salt, iterations);
        return algorithm + "$" + iterations + "$" + codec.encode(salt) + "$" + codec.encode(dk);
    }

    /**
     * Совпадает ли PIN с сохранённым хешем. Любая ошибка разбора — «не совпадает».
     * Алгоритм и число итераций берутся из самой строки хеша, поэтому старые
     * хеши проверяются и после смены настроек по умолчанию.
     */
    static boolean matches(String stored, String pin, Codec codec) {
        try {
            String[] parts = stored.split("\\$");
            if (parts.length != 4) return false;
            int iterations = Integer.parseInt(parts[1]);
            // Защита от испорченной строки: слишком мало итераций — слабый хеш,
            // слишком много — зависание на проверке.
            if (iterations < 1_000 || iterations > 10_000_000) return false;
            byte[] salt = codec.decode(parts[2]);
            byte[] expected = codec.decode(parts[3]);
            byte[] actual = derive(parts[0], pin, salt, iterations);
            // Сравнение за постоянное время: по задержке нельзя узнать, сколько байтов совпало.
            return MessageDigest.isEqual(expected, actual);
        } catch (Exception e) {
            return false;
        }
    }

    private static byte[] derive(String algorithm, String pin, byte[] salt, int iterations) {
        PBEKeySpec spec = new PBEKeySpec(pin.toCharArray(), salt, iterations, 256);
        try {
            return SecretKeyFactory.getInstance(algorithm).generateSecret(spec).getEncoded();
        } catch (Exception e) {
            throw new IllegalStateException("PBKDF2 недоступен", e);
        } finally {
            spec.clearPassword();
        }
    }
}
