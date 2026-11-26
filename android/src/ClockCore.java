package com.example.kletb;

/**
 * Вычисления доверенного времени без зависимостей от Android.
 *
 * Зачем отдельный класс: TrustedClock работает с SharedPreferences, SystemClock
 * и Settings, а их нельзя запустить на обычной JVM. Вся логика, от которой
 * зависит защита от перевода часов, собрана здесь, и её проверяет
 * qa/TrustedClockCheck.java без телефона и эмулятора. TrustedClock только
 * читает и сохраняет состояние, а решения принимает этот класс.
 */
final class ClockCore {
    private ClockCore() {}

    /** Сохранённое состояние часов (см. описание в TrustedClock). */
    static final class Anchor {
        final boolean present;      // false — первый запуск, якоря ещё нет
        final long wall, elapsed;   // доверенное время и elapsedRealtime в момент привязки
        final int boot;             // номер загрузки устройства (-1, если неизвестен)
        final long floor;           // последняя известная нижняя граница доверенного времени
        Anchor(boolean present, long wall, long elapsed, int boot, long floor) {
            this.present = present; this.wall = wall; this.elapsed = elapsed; this.boot = boot; this.floor = floor;
        }
        static Anchor none() { return new Anchor(false, 0, 0, -1, 0); }
    }

    /** Результат: доверенное время и что нужно сохранить. */
    static final class Result {
        final long trusted;
        final Anchor newAnchor;     // не null — переставить якорь (первый запуск или перезагрузка)
        final boolean saveFloor;    // true — обновить floor (= trusted)
        Result(long trusted, Anchor newAnchor, boolean saveFloor) {
            this.trusted = trusted; this.newAnchor = newAnchor; this.saveFloor = saveFloor;
        }
    }

    /** floor сохраняется не чаще раза в минуту. */
    static final long FLOOR_STEP = 60_000L;
    /** Расхождение меньше двух минут (обычная NTP-коррекция) не считается подменой часов. */
    static final long TOLERANCE = 120_000L;

    /**
     * Текущее доверенное время.
     * @param a       сохранённый якорь
     * @param elapsed SystemClock.elapsedRealtime() сейчас
     * @param boot    номер загрузки сейчас (-1, если неизвестен)
     * @param wall    System.currentTimeMillis(): используется ТОЛЬКО при первом запуске
     */
    static Result now(Anchor a, long elapsed, int boot, long wall) {
        if (!a.present) {
            // Первый запуск: опереться не на что, кроме системных часов.
            // Ошибку исправит первая синхронизация с сервером.
            return new Result(wall, new Anchor(true, wall, elapsed, boot, wall), false);
        }
        // Та же загрузка, если номер загрузки совпал (или неизвестен) и
        // монотонный счётчик не «откатился» назад.
        boolean sameBoot = elapsed >= a.elapsed && (boot < 0 || a.boot < 0 || boot == a.boot);
        if (!sameBoot) {
            // Была перезагрузка: elapsedRealtime начался с нуля. Нижняя оценка
            // реального времени — последнее известное время + время с загрузки.
            // Реальное время не может быть меньше, поэтому правило не закончится раньше срока.
            long trusted = a.floor + elapsed;
            return new Result(trusted, new Anchor(true, trusted, elapsed, boot, trusted), false);
        }
        // Системные часы не читаем вовсе: только якорь и монотонный таймер.
        long trusted = a.wall + (elapsed - a.elapsed);
        // Время не идёт назад относительно сохранённой нижней границы.
        if (trusted < a.floor) trusted = a.floor;
        return new Result(trusted, null, trusted - a.floor >= FLOOR_STEP);
    }

    /**
     * Принять ли время сервера, и не слишком ли оно похоже на мусор.
     * Отсекаем отсутствующий заголовок Date (0) и даты раньше 2024 года.
     */
    static boolean plausibleServerTime(long serverMillis) {
        return serverMillis >= 1_704_067_200_000L;
    }

    /** Расхождение «системное − доверенное». Меньше TOLERANCE считается нулём. */
    static long skew(long wall, long trusted) {
        long skew = wall - trusted;
        return Math.abs(skew) < TOLERANCE ? 0 : skew;
    }

    /**
     * Начало интервала запроса UsageStatsManager в СИСТЕМНОЙ шкале. События
     * помечены системным временем, и после подмены часов часть событий дня
     * записана в старой шкале, а часть в новой. Берём более раннюю границу,
     * чтобы попали обе: при сомнении учитываем больше, а не меньше.
     */
    static long usageStart(long trustedStart, long skew) {
        return Math.min(trustedStart, trustedStart + skew);
    }

    /**
     * Попадает ли время ЧЧ:ММ в окно [start, end). Окно может переходить через
     * полночь (23:00–07:00). Строки в формате "ЧЧ:ММ" сравниваются лексикографически.
     */
    static boolean inWindow(String clock, String start, String end) {
        boolean after = clock.compareTo(start) >= 0, before = clock.compareTo(end) < 0;
        return start.compareTo(end) < 0 ? after && before : after || before;
    }
}
