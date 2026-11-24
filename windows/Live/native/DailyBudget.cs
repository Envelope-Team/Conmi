using System;

namespace Conmi.ScreenTime {
 public sealed class DailyBudget {
    public int Minutes;
    public bool SkipIdle;
    public long PeriodEnd;
    public bool Frozen { get { return PeriodEnd > DateTimeOffset.UtcNow.ToUnixTimeMilliseconds(); } }
    public void StartPeriod(int days) {
        if(days<1 || days>30)throw new ArgumentOutOfRangeException("days");
        PeriodEnd=DateTimeOffset.UtcNow.AddDays(days).ToUnixTimeMilliseconds();
        SupportCase="C-"+Guid.NewGuid().ToString("N").ToUpperInvariant();
    }
    public double UsedSeconds;
    public string Day = "", ReleasedDay = "";
    public string SupportCase = "";
    public string PendingSupportAck = "";
    public bool Reached { get { return Minutes > 0 && ReleasedDay != Day && UsedSeconds >= Minutes * 60; } }

    public void Advance(DateTime local, double elapsed, bool wasUnlocked) {
        string day = local.ToString("yyyy-MM-dd");
        if (String.CompareOrdinal(day, Day) < 0) return;
        if (Day != day) {
            Day = day;
            if(PeriodEnd==0) SupportCase = "";
            UsedSeconds = 0;
            elapsed = Math.Min(elapsed, local.TimeOfDay.TotalSeconds);
        }
        if (Minutes > 0 && wasUnlocked && elapsed > 0 && elapsed <= 3 && !Double.IsNaN(elapsed))
            UsedSeconds += elapsed;
    }

    public void SetMinutes(int minutes) {
        if (minutes < 0 || minutes > 480 || minutes % 15 != 0)
            throw new ArgumentException("Выберите время от 15 минут до 8 часов.");
        if (minutes != Minutes || ReleasedDay == Day) SupportCase = "";
        Minutes = minutes;
        ReleasedDay = "";
    }
 }
}
