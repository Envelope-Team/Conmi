# Сайт поддержки и снятие ограничений

Исходники: [`support/worker.mjs`](../support/worker.mjs), [`support/schema.sql`](../support/schema.sql), [`support/wrangler.jsonc`](../support/wrangler.jsonc), статический сайт — [`support/public/`](../support/public/).

Это Cloudflare Worker с базой D1. Адрес, который зашит в клиенты: `https://support.pleta.workers.dev`.

## Из чего состоит

| Часть | Путь | Для кого |
|---|---|---|
| Справка (RU/EN) | `/`, `/en/`, `/guides/`, `/help/`, `/privacy/`, `/recovery/` | Все. Статические файлы из `public/`, работают без JavaScript |
| Обращение | `/ticket/open`, `/ticket` | Пользователь |
| Кабинет оператора | `/desk`, `/desk/<id>`, `/desk/unlock` | Оператор (Basic-авторизация) |
| API устройства | `/api/request`, `/api/status`, `/api/ack` | Conmi.Live.exe и Browser Guard |

Worker обрабатывает только перечисленные динамические пути, всё остальное отдаёт из `public/` (`env.ASSETS`).

## Статусы обращения

```mermaid
stateDiagram-v2
  [*] --> open: /api/request или форма на сайте
  open --> requested: оператор нажал «Снять ограничения»
  requested --> applied: устройство сняло правила и вызвало /api/ack
  open --> expired: истёк срок (expires)
```

`expired` — вычисляемое состояние: в базе остаётся `open`, просто `expires` в прошлом. Снять ограничение по истёкшему обращению нельзя. Обращения, созданные с сайта (`session = 'web'`), — это просто переписка: снять по ним ограничения нельзя.

## Страницы пользователя

### `GET /ticket/open`

Форма из трёх частей: новое сообщение, ввод кода обращения и «быстрая разблокировка». Язык выбирается параметром `?lang=en|ru` или по `Accept-Language`.

### `POST /ticket/open`

| Поле формы | Действие |
|---|---|
| `message` | Создаёт обращение с сайта, ставит cookie и перенаправляет `303 → /ticket` |
| `key` | Открывает существующее обращение по коду `<id>.<reader>` |
| `appId` | Показывает цену быстрой разблокировки. Оплата пока не подключена |

Cookie: `__Host-case=<id>.<reader>; Secure; HttpOnly; SameSite=Strict; Max-Age=30 дней`. Это личный ключ к переписке. На сервере хранится только SHA-256 от `reader`.

### `GET/POST /ticket`

Переписка по cookie. `POST` с полем `message` добавляет сообщение.

## Кабинет оператора

Доступ по HTTP Basic: логин `support`, пароль — секрет `STAFF_PASSWORD` в Cloudflare.

| Путь | Действие |
|---|---|
| `GET /desk` | 200 последних обращений и форма поиска |
| `POST /desk/unlock` | Поиск по ID клиента (16 hex) или ID обращения (UUID). Ищутся только действующие обращения от устройств |
| `GET /desk/<id>` | Переписка |
| `POST /desk/<id>` `message=…` | Ответ оператора |
| `POST /desk/<id>` `release=yes` | Одобрить снятие: `open` → `requested` |

## API устройства

### `POST /api/request`

Создаёт обращение. `Content-Type: application/json`.

```json
{"client":"A1B2C3D4E5F60708","session":1764000000000,"expires":1764086400000}
```

| Поле | Правило |
|---|---|
| `client` | 16 символов `A-F0-9`: код клиента расширения или часть ссылки Windows |
| `session` | 13 цифр: время начала периода ограничений, мс |
| `expires` | Конец периода, мс. В будущем, не дальше 31 дня |

Ответ:

```json
{"id":"<uuid>","reader":"<uuid>","device":"<uuid>"}
```

- `id.reader` — код, который пользователь вводит на сайте.
- `device` — секрет устройства для `/api/status` и `/api/ack`. На сервере хранится только его SHA-256.
- Windows хранит обращение в папке данных, зашифрованным DPAPI (`ProtectedData`, область текущего пользователя).

### `GET /api/status?id=<id>`

`Authorization: Bearer <device>`. Ответ: `{"session":"…","state":"open|requested|applied"}`. Неверный секрет — `403`.

Устройство снимает ограничения, только если `state == "requested"` и `session` совпадает с текущим периодом. Так одобрение старого обращения не снимет новое ограничение.

### `POST /api/ack?id=<id>`

`Authorization: Bearer <device>`. Переводит `requested` → `applied`. Ответ как у `/api/status`.

## Защита

| Что | Как |
|---|---|
| XSS | Весь вывод экранируется. Страницы Worker отдаются с CSP `default-src 'none'`: скрипты на них не выполняются вообще |
| CSRF | `POST` форм принимается, только если `Origin` равен origin сайта (или `Origin: null` при `Sec-Fetch-Site: same-origin`) |
| Встраивание во фреймы | `frame-ancestors 'none'` |
| Секреты обращений | 122-битные UUIDv4. В D1 хранится только SHA-256 |
| Пароль кабинета | Сравнение SHA-256 обеих строк. После 10 неверных паролей за 15 минут кабинет для адреса закрыт (`429`) |
| Спам | Лимиты по адресу (`CF-Connecting-IP`): обращения с сайта 5/ч, от устройств 10/ч, сообщения 30/ч, ввод кода 20/ч |
| Хранение | Cron `0 3 * * *` удаляет обращения, истёкшие больше 60 дней назад, и их переписку |

Счётчики лимитов лежат в таблице `rate`. Вместо IP хранится SHA-256 от названия лимита и адреса.

## Схема D1

```sql
tickets(id TEXT PRIMARY KEY, client TEXT, session TEXT, expires INTEGER, reader TEXT, device TEXT, state TEXT DEFAULT 'open')
messages(id INTEGER PRIMARY KEY, ticket TEXT, author TEXT, body TEXT)   -- author: 'User' или 'Conmi'
rate(key TEXT, bucket INTEGER, count INTEGER, expires INTEGER, PRIMARY KEY(key, bucket))
```

## Публикация и тесты

Развёртывание описано в [deployment.md](deployment.md#сайт-поддержки-cloudflare). Тесты без Cloudflare: `node support/qa/worker.mjs` (D1 эмулируется на `node:sqlite`).

## Что ещё нужно перед публичным запуском

- Личные аккаунты операторов вместо общего пароля, например через Cloudflare Access на `/desk*`.
- Реальный адрес почты поддержки в `public/assets/config.js`, адреса в `sitemap.xml` и `robots.txt`.
- Подключение оплаты для быстрой разблокировки (см. [payments-grpc.md](payments-grpc.md)).
