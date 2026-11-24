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
            if (!pin.isEmpty() && pin.length() < 4) {
                Toast.makeText(this, "Введите минимум четыре цифры", Toast.LENGTH_SHORT).show();
                return;
            }
            if (!pin.isEmpty()) AppPrefs.setPin(this, pin);
            finish();
        });
        findViewById(R.id.btnBack).setOnClickListener(v -> finish());
    }
}


