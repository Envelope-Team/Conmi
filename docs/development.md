# Разработка

## Что нужно установить

[Pixi](https://pixi.prefix.dev/latest/installation/) используется для автоматической установки инструментов под Windows и Linux.
Окружения разделены по платформам, поэтому ставится только нужное:

| Окружение | Вход | Что устанавливает |
|---|---|---|
| `default` | `pixi shell` | все инструменты сразу (как раньше) |
| `android` | `pixi shell -e android` | Node.js, JDK 17, Android CLI, PowerShell |
| `windows` | `pixi shell -e windows` | Node.js, PowerShell, .NET |
| `server` | `pixi shell -e server` | Go, PostgreSQL |
| `ci` | `pixi shell -e ci` | `act` для локального запуска GitHub Actions |

Задачи привязаны к окружениям: например, `pixi run -e android android-build` или `pixi run -e windows windows`.
Без `-e` используется полное окружение `default`.

| Компонент | Инструменты |
|---|---|
| API чатов, поддержка, проверки Windows UI | Node.js 24+ (используются `node:sqlite` и `fetch`) |
| Android | JDK 17+, Android SDK: `platforms/android-35`, `build-tools` 35 (`aapt2`, `d8`, `zipalign`, `apksigner`) |
| Windows native и Strict | Windows 10/11 x64, .NET Framework 4.x (компилятор `csc` из него), PowerShell |
| Платёжный сервер | Go 1.26+, PostgreSQL 12+ (проверено на 17) или Docker для тестов |
| Публикация поддержки | `npx wrangler` (ставится по требованию) |

## Получить код

```bash
git clone https://github.com/Envelope-Team/Conmi.git
cd Conmi
```

Новую работу ведите в ветке от `main` и сливайте через pull request. Правила коммитов — в [CONTRIBUTING.md](../CONTRIBUTING.md).

## Запуск компонентов локально

### API чатов

```bash
cd android/chat-server
CHAT_DB=/tmp/chat.sqlite node server.mjs
curl http://127.0.0.1:8787/healthz
```

Android-клиент берёт адрес API из `SharedPreferences` (`taskChat` → `base`, по умолчанию `https://api.pleta.org`). Cleartext HTTP на Android запрещён, а `TrustedClock` синхронизируется только по HTTPS. Поэтому для отладки на эмуляторе пробросьте локальный сервер через HTTPS-туннель или временно поменяйте адрес по умолчанию в `ChatActivity.java`. Такие изменения не коммитьте.

### Сайт поддержки

Без Cloudflare — только через тесты (`node support/qa/worker.mjs`). С Cloudflare:

```bash
cd support
npx wrangler d1 execute conmi-support --local --file=schema.sql
echo 'STAFF_PASSWORD=local-dev-password' > .dev.vars     # .dev.vars не коммитится
npx wrangler dev
```

### Windows Live

```cmd
windows\Start.cmd
```

### Платёжный сервер

```bash
docker run -d --rm --name pg -e POSTGRES_PASSWORD=dev -p 127.0.0.1:5432:5432 postgres:17-alpine
cd gRPC
cp data.env.example data.env     # заполните: DATABASE_URL, PG_ADMIN_DSN, xpubBit, GRPC_TOKEN
go run . -init-db
go run .
GRPC_TOKEN=<тот же токен> go run ./cmd/client
```

Тестовый xpub можно получить из любого тестового кошелька. Не используйте xpub кошелька с реальными средствами для экспериментов.

## Тесты

| Команда | Откуда | Время | Что проверяет |
|---|---|---|---|
| `node qa/chat.mjs` | `android/` | ~5 с | Протокол API чатов, лимиты, квоты, уборка |
| `javac -d /tmp/qa src/UsageClock.java src/Invitation.java qa/*.java && java -cp /tmp/qa com.example.kletb.ClockCheck && java -cp /tmp/qa com.example.kletb.InvitationCheck` | `android/` | ~2 с | Подсчёт времени и разбор приглашений |
| `node qa/worker.mjs` | `support/` | ~1 с | Worker поддержки: API, формы, лимиты, CSRF, экранирование, очистка |
| `node browser-check.cjs` | `windows/Live/` | ~1 с | Логика Browser Guard |
| `node live-check.cjs` и др. `*-check.cjs` | `windows/Live/` | ~1 с | Интерфейс на имитации DOM |
| `node http-smoke.cjs`, `node native-smoke.cjs` | `windows/Live/` на Windows | ~10 с | Локальный сервер и native-компонент |
| `go vet ./... && go test ./...` | `gRPC/` | ~5 с | Платёжный сервер без базы |
| `TEST_DATABASE_URL=… go test ./database/` | `gRPC/` | ~1 с | Интеграция с PostgreSQL |

### Android

Полная сборка APK — `Build.ps1` на Windows (см. [android.md](android.md#сборка)). Проверить, что код компилируется, можно на любой ОС:

```bash
cd android
SDK=~/Android/Sdk; JAR=$SDK/platforms/android-35/android.jar; BT=$SDK/build-tools/35.0.0; W=$(mktemp -d)
$BT/aapt2 compile --dir res -o $W/res.zip
$BT/aapt2 link -A assets -I $JAR --manifest AndroidManifest.xml --java $W/gen -o $W/raw.apk $W/res.zip
mkdir $W/classes && javac --release 8 -encoding UTF-8 -cp $JAR -d $W/classes $(find src $W/gen -name '*.java')
```

## CI

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) при каждом пуше в `main` и каждом pull request параллельно запускает:

| Задача | Раннер | Что делает |
|---|---|---|
| `node` | Ubuntu | `qa/chat.mjs`, `qa/worker.mjs`, все `*-check.cjs` Windows-интерфейса |
| `android` | Ubuntu | Компиляция приложения (aapt2 + javac), `TrustedClockCheck`, `PinCheck`, `ClockCheck`, `InvitationCheck` |
| `go` | Ubuntu + PostgreSQL 17 | `go build`, `go vet`, `go test` с интеграцией базы, `govulncheck` |
| `windows` | Windows | Сборка `Conmi.Live.exe` и Strict, `Test-Build.ps1`, `http-smoke.cjs`, `native-smoke.cjs` |
| `secrets` | Ubuntu | gitleaks по коммитам пуша или pull request (настройки — `.gitleaks.toml`) |

Красный CI — повод не сливать pull request. Если упал `secrets`, сначала смените утёкший секрет, а потом переписывайте коммит ([security.md](security.md#если-секрет-утёк)).

## Перед pull request

- [ ] Прогнаны тесты затронутых компонентов.
- [ ] Для нового поведения добавлены проверки.
- [ ] Обновлена документация в `docs/`, если менялся протокол, хранение или развёртывание.
- [ ] `git status` не показывает `.env`, ключей, баз и сборок.
- [ ] Сообщения коммитов по [Conventional Commits](../CONTRIBUTING.md).

## Стиль кода

- **Без лишних зависимостей.** Почти весь проект работает на стандартных библиотеках. Новая зависимость — повод для обсуждения в PR.
- **Комментарии на русском** там, где решение неочевидно, особенно в коде безопасности: почему так, а не иначе.
- **Go** — `gofmt` и `go vet` без замечаний.
- **Ошибки пользователю — без подробностей**, подробности — в лог сервера.
