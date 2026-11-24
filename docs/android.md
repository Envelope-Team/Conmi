# Android-клиент

Исходники: [`android/`](../android/). Версия 0.8-test (versionCode 13). Java 8, Android SDK: minSdk 24 (Android 7.0), targetSdk 32. Сборка без Gradle — скриптом [`Build.ps1`](../android/Build.ps1).

## Экраны

| Activity | Интерфейс | Назначение |
|---|---|---|
| `MainActivity` | WebView `assets/home.html` | Главная: остаток времени, активные правила, последнее срабатывание |
| `LimitActivity` | WebView `assets/limits.html` | Личные лимиты: дневной, по приложениям, ночное расписание. Закрыт, пока действует совместное правило |
| `SettingsActivity` | Android Views | Тема, системные разрешения, PIN, блокировка настроек |
| `ProtectionActivity` | Android Views | Задать PIN |
| `ChatActivity` | Android Views | Создание и принятие заданий, список собеседников, чат. Принимает ссылки `conmi://invite` |
| `RuleActivity` | WebView `assets/tasks.html` | Совместные правила: предложить, принять, поделиться каталогом, включить паузу интернета |

### WebView и мост JavaScript

Три экрана — локальные HTML-страницы из `assets/` с мостом `Phone` (`addJavascriptInterface`). Как они защищены:

- страницы грузятся только из `file:///android_asset/`, переходы запрещены (`shouldOverrideUrlLoading` → `true`);
- `setBlockNetworkLoads(true)` и `setAllowContentAccess(false)`: страница не может ничего загрузить из сети или content-провайдеров;
- в каждом HTML своя CSP: `default-src 'none'`, скрипты только встроенные;
- данные с сервера и названия приложений выводятся через `textContent` или `esc()`, а не через `innerHTML`.

Так мост `Phone` доступен только нашим страницам, и внедрить в них скрипт через данные собеседника нельзя.

## Как применяются ограничения

| Класс | Системный механизм | Что делает |
|---|---|---|
| `Budget`, `UsageClock` | `UsageStatsManager` (доступ к статистике) | Считают время активных приложений по событиям `ACTIVITY_RESUMED/PAUSED`, экрана и блокировки |
| `LimitNotice` | `AccessibilityService` | При смене активного приложения проверяет лимиты. Если время вышло, возвращает на домашний экран и показывает причину. Читает только имя пакета (`canRetrieveWindowContent=false`) |
| `PauseNetwork` | `VpnService` | В окно расписания поднимает локальный VPN без выхода в интернет. Трафик всех приложений, кроме Conmi, отбрасывается |
| `TrustedClock` | `SystemClock.elapsedRealtime` + время сервера | Даёт «доверенное» время для всех проверок сроков (подробнее ниже) |
| `BootReceiver` | `BOOT_COMPLETED`, `MY_PACKAGE_REPLACED` | После перезагрузки и обновления восстанавливает паузу интернета |
| `PinGuard` | PBKDF2 | Хранит и проверяет PIN, ограничивает число попыток |
| `Catalog` | `PackageManager` | Список приложений с иконками и категориями. Исключает Conmi, звонилку, экстренные вызовы, лаунчер и настройки — их никогда не блокируют |

Порядок проверки в `LimitNotice.reason()`:

1. Совместная блокировка категории (`block`).
2. Ночное расписание (личное).
3. Совместный дневной лимит телефона (`device`).
4. Личный дневной лимит.
5. Личный лимит приложения.
6. Совместный лимит категории (`apps`, с учётом «+15 минут»).

### Доверенное время (`TrustedClock`)

Сроки правил, ночное расписание и границы суток раньше считались по системным часам, и их можно было обойти переводом времени. Теперь:

- **якорь** — пара «время Unix + `elapsedRealtime`». Пока телефон не перезагружали, текущее время = якорь + прошедшее по монотонному таймеру;
- **синхронизация** — каждый ответ `api.pleta.org` переставляет якорь по заголовку `Date`. Если нужно, Conmi сам запрашивает `/healthz` (не чаще раза в 2 минуты при ошибках и раза в 6 часов после успеха);
- **после перезагрузки** берётся нижняя оценка: последнее известное время + время с загрузки. Правило может продлиться дольше срока, но раньше не закончится;
- для событий `UsageStatsManager`, у которых метки в системном времени, `Budget` расширяет интервал запроса при расхождении часов больше 2 минут.

### PIN (`PinGuard`)

- Хранится PBKDF2-хеш с солью 16 байт, 20 000 итераций: `PBKDF2WithHmacSHA256` на Android 8+, `PBKDF2WithHmacSHA1` на 7.x.
- После 5 ошибок подряд включается пауза 30 с, затем 60 с, 120 с… до 1 часа. Отсчёт по `TrustedClock`.
- PIN закрывает «Мои лимиты», «Настройки» и «Завершить на этом телефоне».
- Старый PIN, хранившийся открытым текстом, один раз переводится в хеш при запуске.

## Хранилище (SharedPreferences)

| Файл | Ключи | Что хранит |
|---|---|---|
| `taskChat` | `token`, `base`, `room`, `invite`, `guestRoom`, `joining*`, `pending*`, `draft*`, `file.*` | Bearer-токен участника, адрес API, текущая комната, черновики |
| `taskContacts` | `invite.<room>`, `name.`, `note.`, `accepted.`, `closed.`, `code.`, `author.` | Собеседники, заметки о них (только локально), коды приглашений |
| `parental` | `limitMin`, `dailyOn`, `perApp`, `nightOn/From/To`, `locked`, `pinHash`, `pinFails`, `pinBlockedUntil` | Личные лимиты и PIN |
| `budget` | `rule`, `pauseWanted` | Действующее совместное правило, включена ли пауза пользователем |
| `trustedClock` | `anchorWall`, `anchorElapsed`, `anchorBoot`, `floor` | Якорь доверенных часов |
| `lastLimit` | `text`, `at`, `group` | Последнее срабатывание ограничения |
| `appearance` | `theme` | Тема `ice` / `plum` / `graphite` |

Все данные исключены из облачного бэкапа и из переноса на новое устройство (`res/xml/data_extraction_rules.xml`, `backup_rules.xml`).

## Разрешения

| Разрешение | Зачем |
|---|---|
| `INTERNET` | Связь с `api.pleta.org` |
| `PACKAGE_USAGE_STATS` | Учёт времени. Выдаётся вручную в настройках Android |
| `BIND_ACCESSIBILITY_SERVICE` (служба) | Возврат на домашний экран. Включается вручную в спецвозможностях |
| `BIND_VPN_SERVICE` (служба) | Пауза интернета. Android спрашивает согласие при первом включении |
| `FOREGROUND_SERVICE` | Уведомление, пока работает пауза |
| `RECEIVE_BOOT_COMPLETED` | Восстановление паузы после перезагрузки |

## Ссылки-приглашения

`ChatActivity` принимает `conmi://invite/...` (`exported=true`). Ссылка только подставляет код в поле: принять задание пользователь должен сам. `Invitation.parse()` понимает коды `CN-XXXX-XXXX-XXXX` (с дефисами, пробелами или без) и старый формат `<room>/<invite>`.

## Сборка

```powershell
$env:CONMI_KEYSTORE = "C:\keys\conmi.jks"
$env:CONMI_SIGN_PASSWORD = "<пароль>"
.\android\Build.ps1 -BuildTools "C:\Android\build-tools\35.0.0" `
                    -AndroidJar "C:\Android\platforms\android-35\android.jar" `
                    -Jdk "C:\Java\jdk-17"
```

Шаги: `aapt2 compile/link` (пакет переименовывается в `org.pleta.conmi.preview`) → `javac -source 8` → `D8` → `zipalign` → `apksigner`. Результат — `Conmi-test.apk`. Для обновления уже установленных копий нужен тот же ключ.

Проверить компиляцию на Linux без подписи можно так (см. [development.md](development.md#android)):

```bash
aapt2 compile --dir res -o /tmp/res.zip
aapt2 link -A assets -I $ANDROID_JAR --manifest AndroidManifest.xml --java /tmp/gen -o /tmp/raw.apk /tmp/res.zip
javac --release 8 -cp $ANDROID_JAR -d /tmp/classes $(find src /tmp/gen -name '*.java')
```

## Тесты

| Команда (из `android/`) | Что проверяет |
|---|---|
| `node qa/chat.mjs` | Весь API сервера |
| `java ClockCheck` | Подсчёт времени `UsageClock` |
| `java InvitationCheck` | Разбор кодов приглашений |

Поведение служб Android (спецвозможности, VPN, перезагрузка) автотестами не покрыто, его проверяют на устройствах. Сценарии — в [`android/README.md`](../android/README.md).
