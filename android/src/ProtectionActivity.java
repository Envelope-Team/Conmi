package com.example.kletb;

import android.annotation.SuppressLint;
import android.os.Bundle;
import android.text.InputType;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.Toast;

import android.app.Activity;

public class ProtectionActivity extends Appearance {

    @SuppressLint("MissingInflatedId")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_protection);

        @SuppressLint({"MissingInflatedId", "LocalSuppress"}) EditText etPin = findViewById(R.id.etPin);
        etPin.setInputType(InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_VARIATION_PASSWORD);


        findViewById(R.id.btnSave).setOnClickListener(v -> {
            String pin = etPin.getText().toString();
            // Пустое поле означает «оставить прежний PIN», как и раньше.
            if (pin.isEmpty()) { finish(); return; }
            // Раньше длина не ограничивалась сверху и не проверялось, что введены цифры
            // (клавиатуру можно переключить). Теперь только цифры, от 4 до 12 знаков.
            if (!PinGuard.valid(pin)) {
                Toast.makeText(this, "PIN: от " + PinGuard.MIN_LENGTH + " до " + PinGuard.MAX_LENGTH + " цифр", Toast.LENGTH_SHORT).show();
                return;
            }
            // Сохраняем только хеш. PBKDF2 считается в фоне, кнопку блокируем от повторных нажатий.
            v.setEnabled(false);
            PinGuard.setAsync(this, pin, () -> {
                Toast.makeText(this, "PIN сохранён", Toast.LENGTH_SHORT).show();
                finish();
            });
        });
        findViewById(R.id.btnBack).setOnClickListener(v -> finish());
    }
}


