using System;
using System.Globalization;

namespace Conmi.Strict {
    public sealed class StrictClock {
        public string Day = "";
        public int Seconds, Minutes;
        public bool Warned, Held;
        public bool Expired { get { return Seconds >= Minutes * 60; } }

        public void Reset(DateTime local) {
            Day = local.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture);
            Seconds = 0;
            Warned = false;
            Held = false;
        }

        // Reserve small blocks before the next interval: a power cut cannot replay a block.
        public void Reserve(int seconds) { Seconds = Math.Min(Minutes * 60, Seconds + seconds); }
        public bool WarningDue { get { return !Warned && Seconds >= Minutes * 60 - 300; } }
        public string Encode() { return String.Join("|", Day, Seconds, Warned, Held); }
        public static StrictClock Load(int minutes, string row) {
            var clock = new StrictClock { Minutes=minutes };
            if (minutes < 15 || minutes > 480 || minutes % 15 != 0) throw new FormatException("Invalid daily limit");
            if (String.IsNullOrEmpty(row)) return clock;
            string[] parts = row.Split('|');
            DateTime date;
            if (parts.Length != 4 || !DateTime.TryParseExact(parts[0],"yyyy-MM-dd", CultureInfo.InvariantCulture, DateTimeStyles.None,out date)
                || !Int32.TryParse(parts[1],out clock.Seconds) || clock.Seconds < 0 || clock.Seconds > 86400
                || !Boolean.TryParse(parts[2],out clock.Warned) || !Boolean.TryParse(parts[3],out clock.Held)) throw new FormatException("Invalid saved budget");
            clock.Day = parts[0];
            return clock;
        }
    }
}
