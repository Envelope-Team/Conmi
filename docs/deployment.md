# Развёртывание

**Отправка кода на GitHub ничего не обновляет.** Каждый компонент выкатывается отдельно. Перед любым развёртыванием прогоните тесты затронутой части ([development.md](development.md)).

## API чатов (VPS, api.pleta.org)

### Текущая конфигурация

| Что | Где |
|---|---|
| Контейнер `conmi-chat` (Node.js) | Сеть хоста, слушает `127.0.0.1:8787`. Код монтируется из `/opt/conmi-chat` в `/app` |
| База | Docker volume `conmi-chat-data` → `/data/chat.sqlite` |
| Контейнер `conmi-edge` (Caddy) | Сеть хоста, порты 80/443, TLS-сертификат для `api.pleta.org`, конфигурация `/opt/conmi-edge/Caddyfile` |
| Firewall | `firewalld`, зона `public`: открыты только `http` и `https` |

Caddy сам передаёт реальный адрес клиента в `X-Forwarded-For`, по нему сервер считает лимиты. Дополнительная настройка не нужна.

### Обновление

```bash
scp android/chat-server/server.mjs android/chat-server/rules.mjs android/chat-server/install-vps.sh root@<vps>:/root/conmi-update/
ssh root@<vps> 'bash /root/conmi-update/install-vps.sh'
```

Что делает [`install-vps.sh`](../android/chat-server/install-vps.sh):

1. Проверяет, что контейнеры, тома и firewall настроены как ожидается. Если нет, останавливается, ничего не меняя.
2. Сохраняет копию кода и базы (`VACUUM INTO`) в `/root/conmi-backup.*`.
3. Ставит новый код и перезапускает `conmi-chat`.
4. Ждёт ответа `/healthz` до 15 секунд. Если ответа нет, возвращает прежний код.
5. Запускает или создаёт `conmi-edge` и проверяет HTTPS снаружи.

### Настройка лимитов

Переменные окружения контейнера `conmi-chat` (`LIMIT_*`, `*_MIB`, `ROOM_*_DAYS`) описаны в [api-chat.md](api-chat.md#ограничения-частоты). Значения по умолчанию подходят для начала.

### Откат вручную

```bash
cp -p /root/conmi-backup.<XXXX>/server.mjs /root/conmi-backup.<XXXX>/rules.mjs /opt/conmi-chat/
docker restart conmi-chat
```

Базу из резервной копии восстанавливайте только при остановленном контейнере.

## Сайт поддержки (Cloudflare)

Первичная настройка:

```bash
cd support
npx wrangler d1 create conmi-support          # id впишите в wrangler.jsonc → database_id
npx wrangler d1 execute conmi-support --remote --file=schema.sql
npx wrangler secret put STAFF_PASSWORD        # длинный случайный ASCII-пароль
npx wrangler deploy
```

Обновление:

```bash
cd support
node qa/worker.mjs                                               # проверки без Cloudflare
npx wrangler d1 execute conmi-support --remote --file=schema.sql # безопасно повторять: IF NOT EXISTS
npx wrangler deploy
```

- `wrangler deploy` также регистрирует cron `0 3 * * *` (очистка старых обращений).
- Перед публикацией сайта заполните `public/assets/config.js` (почта поддержки), `public/sitemap.xml` и `public/robots.txt` — см. [`support/public/README.md`](../support/public/README.md).
- Рекомендуется закрыть `/desk*` через **Cloudflare Access** (Zero Trust → Access → Applications) с личными аккаунтами операторов.

## Платёжный gRPC-сервер

Боевой конфигурации пока нет. Минимальные требования:

1. PostgreSQL с отдельным пользователем для сервиса, у которого права только на базу `crypto_payments`.
2. Один раз: `go run . -init-db` с `PG_ADMIN_DSN` (или создать базу вручную).
3. Сборка: `go build -o conmi-payments .` (Go 1.25+).
4. Запуск с переменными из [payments-grpc.md](payments-grpc.md#конфигурация), лучше как systemd-сервис с `EnvironmentFile=` вне репозитория (права `600`).
5. Если клиенты подключаются по сети — TLS-сертификат и `GRPC_ADDR` на нужный интерфейс. Иначе оставьте `127.0.0.1:5003`.

Пример юнита systemd:

```ini
[Unit]
Description=Conmi payments gRPC
After=network-online.target postgresql.service

[Service]
ExecStart=/opt/conmi-payments/conmi-payments
WorkingDirectory=/opt/conmi-payments
EnvironmentFile=/etc/conmi/payments.env
User=conmi-payments
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

## Android

1. Поднимите `versionCode` и `versionName` в `AndroidManifest.xml`.
2. Соберите `Build.ps1` с прежним ключом (`CONMI_KEYSTORE`, `CONMI_SIGN_PASSWORD`). С другим ключом установленные копии не обновятся.
3. Проверьте на устройствах сценарии из [`android/README.md`](../android/README.md).
4. Приложите APK к GitHub Release с тегом `android-vX.Y`.

Ключ подписи храните вне репозитория, с резервной копией в надёжном месте: потерянный ключ не восстановить.

## Windows

1. Соберите native-компонент: `windows/Live/Build.ps1` (и `Strict/Build.ps1` для строгого режима).
2. Прогоните проверки из [windows.md](windows.md#тесты) на Windows.
3. Положите в `windows/Live/runtime/` файл `node.exe` (Node.js 24 x64 с nodejs.org, сверьте контрольную сумму). В репозитории его нет, `*.exe` исключены в `.gitignore`. Упакуйте папку `windows/` в архив.
4. Приложите архив к GitHub Release с тегом `windows-vX.Y`.

Сборка не подписана сертификатом издателя, поэтому Windows SmartScreen может предупреждать при запуске.
