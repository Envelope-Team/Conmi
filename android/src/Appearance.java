package com.example.kletb;
import android.app.Activity;
import android.content.Context;
import android.os.Bundle;

class Appearance extends Activity {
    static final String[] keys = {"ice","plum","graphite"};
    static final String[] names = {"Ледяная","Сливовая","Графитовая"};
    static String current(Context c) { return c.getSharedPreferences("appearance",0).getString("theme","ice"); }
    private String applied;
    protected void onCreate(Bundle state) {
        applied = current(this);
        setTheme("graphite".equals(applied) ? R.style.Graphite : "plum".equals(applied) ? R.style.Plum : R.style.Ice);
        super.onCreate(state);
    }
    protected void onResume() {
        super.onResume();
        if (!current(this).equals(applied)) recreate();
    }
}
