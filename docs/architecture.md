# Архитектура

## Идея

Conmi помогает соблюдать **добровольные** ограничения экранного времени. Есть два сценария:

1. **Личные лимиты.** Человек сам настраивает их на своём устройстве.
2. **Совместные задания.** Автор (друг, партнёр, родитель) предлагает правило, а получатель смотрит условия и сам решает, принимать ли. Ограничение работает только на устройстве того, кто его принял.

На каждой платформе есть видимый выход из ограничения. Это принцип проекта, а не недоработка (см. [security.md](security.md#модель-угроз)).

## Компоненты и связи

```mermaid
flowchart TB
  subgraph Windows["Компьютер Windows"]
    LiveUI["Интерфейс Live<br/>friendly.html + live.js"]
    LiveSrv["server.cjs<br/>127.0.0.1:18743"]
    Native["Conmi.Live.exe<br/>(C#, .NET Framework)"]
    Guard["Browser Guard<br/>(Chrome/Edge MV3)"]
    Strict["ConmiDailyGuard<br/>(служба Windows)"]
    LiveUI <-->|"HTTP, X-Conmi-Token"| LiveSrv
    LiveSrv <-->|"JSON-строки stdin/stdout"| Native
  end
  subgraph Android["Телефон Android"]
    App["Conmi для Android"]
  end
  subgraph VPS["VPS"]
    Caddy["Caddy, TLS<br/>api.pleta.org"] --> Chat["chat-server<br/>127.0.0.1:8787"] --> ChatDB[("SQLite")]
    Pay["Платёжный gRPC<br/>127.0.0.1:5003"] --> PG[("PostgreSQL")]
  end
  subgraph Cloudflare
    Worker["Worker support<br/>support.pleta.workers.dev"] --> D1[("D1")]
    Site["Статический сайт справки"]
  end
  App -->|"HTTPS JSON"| Caddy
  Native -->|"HTTPS: обращение на снятие"| Worker
  Guard -.->|"HTTPS (вариант из support/)"| Worker
  Pay -.->|"HTTPS: blockstream.info<br/>(монитор, не подключён)"| Internet((Блокчейн))
```

Расположение платёжного сервера на схеме условное: он может работать на том же VPS или на отдельной машине. Боевой конфигурации в репозитории пока нет.

## Что с чем связано

| Связь | Протокол | Аутентификация | Что передаётся |
|---|---|---|---|
| Интерфейс Live → server.cjs | HTTP на loopback | Токен из URL-фрагмента в заголовке `X-Conmi-Token`, проверка `Host` и `Origin` | Снимок состояния, команды |
| server.cjs → Conmi.Live.exe | JSON-строки через stdin/stdout дочернего процесса | Не нужна, это дочерний процесс | Команды, ответы, снимки |
| Android → api.pleta.org | HTTPS, JSON POST | Bearer-UUID участника комнаты | Комнаты, правила, сообщения, вложения |
| Conmi.Live.exe / расширение → Worker поддержки | HTTPS, JSON | Секрет устройства (Bearer) | Обращение на снятие и его статус |
| Пользователь/оператор → Worker | HTTPS, HTML-формы | Cookie `__Host-case` / Basic-авторизация | Переписка, одобрение снятия |
| Клиент → платёжный gRPC | gRPC (TLS, если не loopback) | `authorization: Bearer <GRPC_TOKEN>` | Заказ, адрес и сумма оплаты |
| Browser Guard ↔ интерфейс Live | Нет сетевой связи | — | Код получателя через `data-*` атрибут страницы; задания — JSON-файлом вручную |

**Windows и Android пока не связаны.** Задания между Android-устройствами идут через `api.pleta.org`. Клиент этого API для Windows в планах.

## Жизненный цикл совместного задания (Android)

```mermaid
sequenceDiagram
  participant A as Автор
  participant S as api.pleta.org
  participant G as Получатель
  A->>S: create (текст, plan, invite-секрет)
  S-->>A: код CN-XXXX-XXXX-XXXX
  A-->>G: код через любой мессенджер
  G->>S: /invites/resolve (код)
  S-->>G: условия + invite-секрет
  G->>G: сверяет условия с приложениями на телефоне
  G->>S: accept (invite, confirmPlan, список затронутых приложений)
  S-->>G: правило state=accepted, срок until
  Note over G: правило сохраняется в SharedPreferences,<br/>LimitNotice / PauseNetwork начинают применять его
  A->>S: read (опрос раз в 5 с)
  G->>S: extraAsk (+15 минут)
  A->>S: extraDecide (approved)
  G->>S: extraAck
```

После принятия автор может предлагать новые правила (`propose`), а получатель — принимать или отклонять их (`decide`). Подробный протокол — в [api-chat.md](api-chat.md).

## Жизненный цикл снятия ограничения через поддержку (Windows)

1. Дневной лимит компьютера исчерпан, и Conmi.Live.exe показывает окно перерыва с кодом обращения `C-…`.
2. Пользователь просит снять ограничение. Conmi.Live.exe создаёт обращение `POST /api/request` и хранит его секреты локально, зашифрованными DPAPI.
3. Пользователь открывает сайт поддержки, вводит личный код и переписывается с оператором.
4. Оператор в `/desk` нажимает «Снять ограничения». Статус обращения становится `requested`.
5. Conmi.Live.exe при опросе `/api/status` видит `requested`, снимает ограничения и подтверждает `POST /api/ack`. Статус становится `applied`.

Подробности — в [support.md](support.md).

## Технологии

| Часть | Язык и платформа | Внешние зависимости |
|---|---|---|
| Windows Live UI и сервер | JavaScript, Node.js 24 | Нет (только встроенные модули Node) |
| Windows native | C#, .NET Framework 4.x | Нет (только библиотеки .NET Framework) |
| Browser Guard | JavaScript, Manifest V3 | Нет |
| Android | Java 8, Android SDK (minSdk 24, targetSdk 32), WebView | Нет (сборка без Gradle) |
| API чатов | Node.js 24, `node:http`, `node:sqlite` | Нет |
| Поддержка | Cloudflare Workers, D1 | `wrangler` только для публикации |
| Платежи | Go 1.26+, gRPC, PostgreSQL | `grpc`, `pgx`, `btcd`, `go-ethereum` (см. `gRPC/go.mod`) |

Почти все компоненты работают без сторонних библиотек. Это осознанный выбор: меньше зависимостей — меньше уязвимостей в цепочке поставок и проще аудит.
