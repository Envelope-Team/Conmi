package com.example.kletb;

import java.util.Base64;

// Проверки PIN (PinCrypto) на обычной JVM.
// Запуск: javac -d out src/PinCrypto.java qa/PinCheck.java && java -cp out com.example.kletb.PinCheck
public class PinCheck {
    static int checks;
    static void ok(boolean value, String what) { checks++; if (!value) throw new AssertionError(what); }

    // java.util.Base64 без переносов строк даёт то же, что android.util.Base64.NO_WRAP.
    static final PinCrypto.Codec CODEC = new PinCrypto.Codec() {
        public String encode(byte[] b) { return Base64.getEncoder().encodeToString(b); }
        public byte[] decode(String s) { return Base64.getDecoder().decode(s); }
    };

    public static void main(String[] args) {
        // Формат PIN.
        ok(PinCrypto.valid("1234") && PinCrypto.valid("123456789012"), "4–12 digits valid");
        ok(!PinCrypto.valid("123") && !PinCrypto.valid("1234567890123"), "length bounds");
        ok(!PinCrypto.valid("12a4") && !PinCrypto.valid("12 34") && !PinCrypto.valid(null), "only digits");
        ok(!PinCrypto.valid("١٢٣٤"), "non-ASCII digits rejected");

        // Хеш: оба алгоритма (Android 8+ и Android 7), верный и неверный PIN.
        for (String alg : new String[]{"PBKDF2WithHmacSHA256", "PBKDF2WithHmacSHA1"}) {
            String stored = PinCrypto.hash("2580", alg, CODEC);
            ok(stored.startsWith(alg + "$" + PinCrypto.ITERATIONS + "$"), alg + " format");
            ok(!stored.contains("2580"), alg + " does not contain the PIN");
            ok(PinCrypto.matches(stored, "2580", CODEC), alg + " correct PIN");
            ok(!PinCrypto.matches(stored, "2581", CODEC), alg + " wrong PIN");
            ok(!PinCrypto.matches(stored, "", CODEC), alg + " empty PIN");
        }

        // Случайная соль: одинаковые PIN дают разные хеши.
        ok(!PinCrypto.hash("1111", "PBKDF2WithHmacSHA256", CODEC).equals(PinCrypto.hash("1111", "PBKDF2WithHmacSHA256", CODEC)), "random salt");

        // Испорченные строки хеша не совпадают и не роняют проверку.
        for (String bad : new String[]{"", "plain", "a$b$c", "PBKDF2WithHmacSHA256$x$AA==$AA==",
                "Unknown$20000$AA==$AA==", "PBKDF2WithHmacSHA256$1$AA==$AA==", "PBKDF2WithHmacSHA256$20000$!!!$AA=="}) {
            ok(!PinCrypto.matches(bad, "1234", CODEC), "corrupt hash: " + bad);
        }

        // Известный вектор: фиксированная соль даёт стабильный результат (формат не сломан).
        byte[] salt = new byte[16];
        String fixed = PinCrypto.hash("1234", salt, "PBKDF2WithHmacSHA256", 20_000, CODEC);
        ok(fixed.equals(PinCrypto.hash("1234", salt, "PBKDF2WithHmacSHA256", 20_000, CODEC)), "deterministic with fixed salt");
        ok(PinCrypto.matches(fixed, "1234", CODEC), "fixed vector verifies");

        // Пауза после ошибок: 5 попыток свободно, затем 30 с, 60 с, 120 с… максимум час.
        ok(PinCrypto.lockoutDelay(0) == 0 && PinCrypto.lockoutDelay(4) == 0, "first five free");
        ok(PinCrypto.lockoutDelay(5) == 30_000, "5th failure: 30 s");
        ok(PinCrypto.lockoutDelay(6) == 60_000, "6th failure: 60 s");
        ok(PinCrypto.lockoutDelay(7) == 120_000, "7th failure: 120 s");
        ok(PinCrypto.lockoutDelay(12) == 3_600_000, "capped at one hour");
        ok(PinCrypto.lockoutDelay(Integer.MAX_VALUE) == 3_600_000, "no overflow");

        System.out.println(checks + " PIN checks passed");
    }
}
