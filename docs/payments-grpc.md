# Платёжный gRPC-сервер

Исходники: [`gRPC/`](../gRPC/). Краткая инструкция запуска — [`gRPC/README.md`](../gRPC/README.md).

**Статус:** в разработке. Сервер создаёт заказы и выдаёт адреса оплаты. Монитор платежей написан, но к серверу не подключён, поэтому оплата пока не подтверждается и разблокировку не выдаёт.

## Устройство

| Пакет | Назначение |
|---|---|
| `main.go` | Чтение конфигурации, подключение к базе, запуск обработчика событий и gRPC-сервера, корректная остановка по SIGTERM |
| `servFunc` | gRPC-сервис `CryptoService`, авторизация, каталог товаров |
| `eventsearch` | Очередь событий. Один обработчик последовательно выполняет запись в базу и возвращает результат вызывающему |
| `database` | PostgreSQL через `pgx`: заказы, транзакции, миграции, выдача уникальных индексов адресов |
| `cryptowallet` | Вывод адресов из xpub: BTC (P2WPKH, `bc1q…`). Есть функции ETH и TRON, но они не используются |
| `cryptowallet/bitcoinmonitor` | Опрос API блокчейна (blockstream.info): поиск платежей на адрес и подсчёт подтверждений |
| `cmd/client` | Тестовый клиент |
| `api` | `user.proto` и сгенерированный код |

## Протокол

```protobuf
service CryptoService {
  rpc CryptoBuy(CryptoBuyRequest) returns (CryptoCheque);
}
message CryptoBuyRequest { string purchase = 1; string name = 2; }
message CryptoCheque     { string accNumber = 1; int64 price = 2; }
```

| Поле | Значение |
|---|---|
| `purchase` | Код товара из серверного каталога. Сейчас один: `"Подписка"` — 100 000 сатоши |
| `name` | Идентификатор пользователя: 1–128 символов UTF-8 без управляющих |
| `accNumber` | Уникальный BTC-адрес для оплаты этого заказа |
| `price` | Сумма к оплате в сатоши. Совпадает с суммой, записанной в заказ |

Обязательные метаданные: `authorization: Bearer <GRPC_TOKEN>`.

### Коды ошибок

| Код gRPC | Когда |
|---|---|
| `Unauthenticated` | Нет токена или токен неверный |
| `InvalidArgument` | Неизвестный `purchase` или неверный `name` |
| `Unavailable` | Очередь событий заполнена, повторите позже |
| `DeadlineExceeded` | Заказ не создан за 10 секунд |
| `Internal` | Ошибка записи в базу. Подробности только в логе сервера |

### Пример вызова

```bash
grpcurl -plaintext -H "authorization: Bearer $GRPC_TOKEN" \
  -d '{"purchase":"Подписка","name":"user-42"}' \
  127.0.0.1:5003 user.v1.CryptoService/CryptoBuy
```

Для `grpcurl` нужен файл `api/user.proto` (`-proto api/user.proto`): reflection на сервере не включён.

## Как создаётся заказ

```mermaid
sequenceDiagram
  participant C as Клиент
  participant S as servFunc
  participant E as eventsearch
  participant D as PostgreSQL
  C->>S: CryptoBuy(purchase, name) + токен
  S->>S: проверка токена, товара и имени; случайный OrderID
  S->>E: Publish(NewOrder, Reply)
  E->>D: nextval('address_index_seq')
  E->>E: адрес = xpub/0/index
  E->>D: INSERT payment_orders
  E-->>S: Result{Order, Err}
  S-->>C: CryptoCheque{адрес, сумма}
```

Чек выдаётся только после успешной записи заказа.

## Схема базы

```sql
payment_orders(order_id TEXT PK, user_id, network, asset, address, expected_amount_atomic NUMERIC(78,0),
               derivation_index BIGINT, status, created_at, updated_at)
  -- status: waiting | detected | confirming | completed | underpaid | expired | cancelled
  -- UNIQUE(network, derivation_index), UNIQUE(network, address)
payment_transactions(id BIGSERIAL PK, network, txid, event_index, order_id → payment_orders,
                     address, amount_atomic, confirmations, block_height, status, created_at, updated_at)
  -- UNIQUE(network, txid, event_index)
SEQUENCE address_index_seq START WITH 2   -- индекс 1 был у старого кода, не выдаём его повторно
```

Миграции выполняются при каждом запуске (`CREATE … IF NOT EXISTS`). Их ошибка останавливает сервер.

## Конфигурация

| Переменная | Обязательна | Назначение |
|---|---|---|
| `DATABASE_URL` | да | Подключение к базе `crypto_payments`. Пользователь — с правами только на эту базу |
| `xpubBit` | да | Расширенный **публичный** ключ основной сети. xprv и ключи тестовой сети отклоняются |
| `GRPC_TOKEN` | да | Общий секрет клиентов, 32+ символа (`openssl rand -hex 32`) |
| `GRPC_ADDR` | нет | По умолчанию `127.0.0.1:5003` |
| `GRPC_TLS_CERT`, `GRPC_TLS_KEY` | если адрес не loopback | PEM-файлы. Без них сервер не будет слушать адрес, доступный из сети |
| `PG_ADMIN_DSN` | только для `-init-db` | Учётная запись с правом создавать базы |

Переменные читаются из окружения. Если рядом лежит `data.env`, он их дополняет, не перезаписывая уже заданные. Шаблон — `data.env.example`.

## Что нужно доделать

1. **Подключить монитор платежей:** периодически вызывать `Scan` для заказов из `ListWaitingOrders`, сохранять платежи (`SavePayment`), обновлять статусы (`UpdateOrderStatus`).
2. **Срок жизни заказа:** переводить в `expired` заказы, не оплаченные за отведённое время.
3. **Постраничная загрузка истории адреса:** blockstream отдаёт ограниченное число транзакций за запрос. С уникальными адресами это редко важно, но для надёжности нужно.
4. **Сравнение суммы:** `completed` только при `сумма ≥ expected_amount_atomic` и нужном числе подтверждений, иначе `underpaid`.
5. **Выдача разблокировки** после `completed` (связь с поддержкой или API Conmi).
6. **Не полагаться на один внешний API:** второй источник или собственный узел Bitcoin.

## Тесты

```bash
cd gRPC
go vet ./... && go test ./...
TEST_DATABASE_URL="postgres://postgres:<пароль>@127.0.0.1:5432/postgres?sslmode=disable" go test ./database/
```

Интеграционный тест базы проверяет миграции, 30 параллельных заказов с разными адресами и запрет повторного адреса.
