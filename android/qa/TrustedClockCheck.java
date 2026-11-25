package com.example.kletb;

// Проверки доверенных часов (ClockCore) на обычной JVM.
// Запуск: javac -d out src/ClockCore.java qa/TrustedClockCheck.java && java -cp out com.example.kletb.TrustedClockCheck
public class TrustedClockCheck {
    static int checks;
    static void eq(long actual, long expected, String what) { checks++; if (actual != expected) throw new AssertionError(what + ": " + actual + " != " + expected); }
    static void ok(boolean value, String what) { checks++; if (!value) throw new AssertionError(what); }

    public static void main(String[] args) {
        final long DAY = 86_400_000L, T = 1_800_000_000_000L; // 2027-01-15, условная «реальная» дата

        // Первый запуск: берём системное время и создаём якорь.
        ClockCore.Result first = ClockCore.now(ClockCore.Anchor.none(), 5_000, 7, T);
        eq(first.trusted, T, "first run uses wall clock");
        ok(first.newAnchor != null && first.newAnchor.present, "first run anchors");
        ClockCore.Anchor a = first.newAnchor;

        // Та же загрузка: время идёт по монотонному таймеру, системные часы игнорируются.
        // Перевод часов на сутки вперёд (wall = T + DAY) ничего не меняет.
        ClockCore.Result later = ClockCore.now(a, 5_000 + 30_000, 7, T + DAY);
        eq(later.trusted, T + 30_000, "same boot ignores wall clock jump");
        ok(later.newAnchor == null, "same boot keeps anchor");
        ok(!later.saveFloor, "floor saved at most once a minute");
        ok(ClockCore.now(a, 5_000 + 61_000, 7, 0).saveFloor, "floor saved after a minute");

        // Перевод часов назад тоже не влияет.
        eq(ClockCore.now(a, 5_000 + 10_000, 7, T - DAY).trusted, T + 10_000, "same boot ignores wall clock going back");

        // Время не опускается ниже сохранённого floor.
        ClockCore.Anchor floorAhead = new ClockCore.Anchor(true, T, 5_000, 7, T + 50_000);
        eq(ClockCore.now(floorAhead, 6_000, 7, 0).trusted, T + 50_000, "never below floor");

        // Перезагрузка (сменился номер загрузки): нижняя оценка floor + время с загрузки.
        // Даже если пользователь перевёл часы вперёд перед перезагрузкой, оценка от них не зависит.
        ClockCore.Anchor beforeReboot = new ClockCore.Anchor(true, T, 5_000_000, 7, T + 100_000);
        ClockCore.Result rebooted = ClockCore.now(beforeReboot, 20_000, 8, T + 10 * DAY);
        eq(rebooted.trusted, T + 100_000 + 20_000, "reboot: lower bound floor + uptime");
        ok(rebooted.newAnchor != null && rebooted.newAnchor.boot == 8, "reboot re-anchors with new boot count");

        // Перезагрузка без номера загрузки: её выдаёт откат elapsedRealtime.
        ClockCore.Anchor noBoot = new ClockCore.Anchor(true, T, 9_000_000, -1, T);
        eq(ClockCore.now(noBoot, 1_000, -1, 0).trusted, T + 1_000, "reboot detected by elapsed going back");

        // После перезагрузки время продолжает идти от нового якоря.
        eq(ClockCore.now(rebooted.newAnchor, 20_000 + 5_000, 8, 0).trusted, T + 125_000, "time continues after reboot");

        // Время сервера: ноль (нет заголовка Date) и старые даты отбрасываются.
        ok(!ClockCore.plausibleServerTime(0), "missing Date rejected");
        ok(!ClockCore.plausibleServerTime(1_600_000_000_000L), "2020 rejected");
        ok(ClockCore.plausibleServerTime(T), "real time accepted");

        // Расхождение часов: до двух минут считается нулём.
        eq(ClockCore.skew(T + 90_000, T), 0, "small skew ignored");
        eq(ClockCore.skew(T + DAY, T), DAY, "large skew reported");
        eq(ClockCore.skew(T - DAY, T), -DAY, "negative skew reported");

        // Начало запроса статистики: при переводе часов вперёд берём доверенную полночь,
        // при переводе назад — сдвинутую раньше. Обе шкалы событий попадают в интервал.
        eq(ClockCore.usageStart(T, DAY), T, "clock forward: trusted start");
        eq(ClockCore.usageStart(T, -DAY), T - DAY, "clock back: earlier start");
        eq(ClockCore.usageStart(T, 0), T, "no skew: unchanged");

        // Окно паузы, в том числе через полночь.
        ok(ClockCore.inWindow("23:30", "23:00", "07:00"), "night window before midnight");
        ok(ClockCore.inWindow("03:00", "23:00", "07:00"), "night window after midnight");
        ok(!ClockCore.inWindow("07:00", "23:00", "07:00"), "end is exclusive");
        ok(!ClockCore.inWindow("12:00", "23:00", "07:00"), "outside night window");
        ok(ClockCore.inWindow("13:00", "12:00", "14:00"), "day window");
        ok(!ClockCore.inWindow("14:00", "12:00", "14:00"), "day window end exclusive");

        System.out.println(checks + " trusted clock checks passed");
    }
}
