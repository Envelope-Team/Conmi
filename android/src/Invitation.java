package com.example.kletb;

import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

final class Invitation {
    private static final String UUID="[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
    private static final Pattern PAIR=Pattern.compile("(?i)(?<![0-9a-f])("+UUID+")/("+UUID+")(?![0-9a-f])");
    private static final Pattern CODE=Pattern.compile("(?i)(?<![A-Za-z0-9])CN[- ]?([2-9A-HJ-NP-Z]{4})[- ]?([2-9A-HJ-NP-Z]{4})[- ]?([2-9A-HJ-NP-Z]{4})(?![A-Za-z0-9])");
    private static final Pattern PERMANENT=Pattern.compile("(?i)(?<![A-Za-z0-9])CM-[0-9a-f]{24}(?![A-Za-z0-9])");
    static String parse(String raw){
        Matcher m=PERMANENT.matcher(raw);
        if(m.find())return m.group().toUpperCase(Locale.ROOT);
        m=CODE.matcher(raw);
        if(m.find())return ("CN-"+m.group(1)+"-"+m.group(2)+"-"+m.group(3)).toUpperCase(Locale.ROOT);
        m=PAIR.matcher(raw.replaceAll("(?i)%2f","/"));
        return m.find()?m.group().toLowerCase(Locale.ROOT):"";
    }
}
