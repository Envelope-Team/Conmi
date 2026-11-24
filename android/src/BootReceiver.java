package com.example.kletb;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/**
 * Восстановление ограничений после перезагрузки телефона и обновления приложения.
 *
 * Проблема: VPN-пауза интернета жила только до перезагрузки. Сервис был
 * START_NOT_STICKY, и приёмника BOOT_COMPLETED не было. Перезагрузка
 * снимала паузу до конца срока задания.
 *
 * Служба спецвозможностей (LimitNotice) после перезагрузки включается
 * системой сама. Её трогать не нужно.
 *
 * Обе широковещательные рассылки защищённые (protected broadcasts): отправить
 * их может только система. Поэтому exported="true" в манифесте не позволит
 * другим приложениям управлять Conmi. Действие всё равно проверяем явно.
 */
public class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        String action = intent == null ? null : intent.getAction();
        if (!Intent.ACTION_BOOT_COMPLETED.equals(action) && !Intent.ACTION_MY_PACKAGE_REPLACED.equals(action)) return;
        // Первое обращение после загрузки переставляет якорь доверенных часов на
        // нижнюю оценку (последнее известное время + время с загрузки). Подробнее в TrustedClock.
        TrustedClock.now(context);
        PauseNetwork.resume(context);
    }
}
