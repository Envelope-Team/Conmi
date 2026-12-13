# Crypto payment server: Bitcoin + Ethereum/EVM

Сервер принимает заявки на оплату через gRPC, выдаёт уникальные адреса из публичных HD-ключей, отслеживает поступления в Bitcoin и настроенных EVM-сетях, сохраняет заказы, платежи и состояние EVM-сканирования в PostgreSQL.

В проекте один процесс приложения, одна база данных, один `eventsearch.EventHandler` и один gRPC-сервер. Bitcoin и EVM используют отдельные кошельки и мониторы.

> **Важно:** это README описывает текущую реализацию, которую мы согласовали в проекте. Перед приёмом реальных средств сначала проверьте конфигурацию RPC, адреса, активы, цены товаров и резервные копии ключей.

## Содержание

- [Возможности и архитектура](#возможности-и-архитектура)
- [Структура пакетов](#структура-пакетов)
- [Требования](#требования)
- [Генерация кошельков](#генерация-кошельков)
- [Настройка окружения](#настройка-окружения)
- [Настройка Ethereum/EVM-сетей](#настройка-ethereumevm-сетей)
- [Маршрутизация товаров](#маршрутизация-товаров)
- [База данных](#база-данных)
- [Запуск](#запуск)
- [Тесты и статический анализ](#тесты-и-статический-анализ)
- [Безопасность](#безопасность)
- [Важные ограничения текущей версии](#важные-ограничения-текущей-версии)

## Возможности и архитектура

### Bitcoin

- Поддерживаются `mainnet` и `testnet4`.
- Адреса генерируются из account-level публичного расширенного ключа `xpubBit`.
- Используется native SegWit P2WPKH (`bc1...` в mainnet и тестовый HRP в testnet4).
- Монитор получает данные через Esplora API.
- Учитываются входящие выходы, исключаются исходящие траты с отслеживаемого адреса.
- Обрабатывается постраничная загрузка транзакций.
- Статус заказа рассчитывается по сумме всех поступлений: `waiting`, `detected`, `confirming`, `underpaid`, `completed`.

### Ethereum и другие EVM-сети

- Список сетей задаётся в `ETH_NETWORKS`; для каждой сети отдельно задаются chain ID и один или несколько JSON-RPC URL.
- Один Ethereum HD-кошелёк используется для всех EVM-сетей текущего процесса. Адрес Ethereum не меняется при переходе между Ethereum, Arbitrum, Base и другими EVM-сетями.
- Адреса выводятся по пути `m/44'/60'/0'/0/index` из account-level `xpubEth`, соответствующего `m/44'/60'/0'`.
- Отслеживаются входящие native-переводы и ERC-20 `Transfer` события для контрактов, перечисленных в `ETH_<NETWORK>_TOKENS`.
- Для сети можно установить отдельное количество подтверждений, начальный блок и finality tag `safe`/`finalized`.
- При включённом `TRACE_INTERNAL_TRANSFERS` дополнительно вызывается `trace_block`. Это работает только с RPC-провайдерами, которые поддерживают соответствующий trace API.
- Состояние сканирования, pending payments и блоки для обнаружения reorg сохраняются в PostgreSQL как network checkpoints и восстанавливаются при старте.

### Поток создания заказа

1. gRPC `CryptoBuy` получает имя товара и имя пользователя.
2. Сеть и актив определяются на сервере по каталогу и `PURCHASE_NETWORKS`/`PURCHASE_ASSETS`. Клиент не может произвольно передать RPC-сеть.
3. `eventsearch` выбирает адресный генератор по `database.Order.Network`.
4. PostgreSQL атомарно выдаёт следующий индекс адреса для выбранной сети.
5. Заказ и адрес сохраняются в `payment_orders`.
6. Фоновый обработчик сканирует Bitcoin и все настроенные EVM-сети, сохраняет обнаруженные платежи и обновляет статус заказа.

## Структура пакетов

| Пакет / файл | Назначение |
|---|---|
| `main.go` | Загружает `data.env`, конфигурацию сетей, кошельки, мониторы, базу, обработчик и gRPC |
| `cryptowallet` | Создаёт BTC- и ETH-адреса из публичных extended keys |
| `cryptowallet/bitcoinmonitor` | Сканер Bitcoin через Esplora |
| `cryptowallet/ethereummonitor` | JSON-RPC монитор EVM-сетей, native transfers и ERC-20 |
| `cryptowallet/data` | Общие конфигурации, структуры EVM-платежей и checkpoints |
| `eventsearch` | Общий обработчик заказов и выбор Bitcoin/EVM-монитора |
| `database` | PostgreSQL: заказы, платежи, индексы адресов и EVM checkpoints |
| `servFunc` | gRPC API, проверка токена, каталог товаров и маршрутизация покупки |
| `api` | Сгенерированный protobuf/gRPC-код; оставьте текущую версию проекта |
| `cmd/walletgen` | Офлайн-генератор production- и test-кошельков |

## Требования

- Go версии, указанной в `go.mod` проекта (проверки проекта выполнялись с Go 1.23).
- PostgreSQL.
- HTTPS Esplora endpoint для Bitcoin (по умолчанию используются публичные Blockstream Esplora endpoints из кода проекта).
- JSON-RPC endpoint для каждой EVM-сети из `ETH_NETWORKS`. Для внешних endpoint используйте HTTPS; HTTP разрешён монитором только для localhost.
- Секрет gRPC длиной не менее 32 символов.

## Генерация кошельков

В архиве к этому README добавлена утилита `cmd/walletgen`. Она создаёт **две независимые HD-иерархии**:

- `PRODUCTION`: Bitcoin mainnet + Ethereum/EVM mainnet;
- `TEST`: Bitcoin testnet4 + Ethereum/EVM testnets.

Для каждого профиля генерируется отдельная случайная BIP-39 мнемоника из 24 слов. Из неё создаётся BIP-39 seed; далее выводятся account-level xprv/xpub и первый адрес с приватным ключом. BIP-39 пакет предоставляет генерацию entropy/mnemonic/seed, а `hdkeychain` — BIP-32 extended keys, child derivation и neutering private extended key в public extended key. См. документацию [go-bip39](https://pkg.go.dev/github.com/tyler-smith/go-bip39) и [hdkeychain](https://pkg.go.dev/github.com/btcsuite/btcd/btcutil/hdkeychain).

### Установка зависимости и запуск

Из корня проекта:

```bash
go get github.com/tyler-smith/go-bip39
go mod tidy
go run ./cmd/walletgen -out wallet-secrets.txt
```

Утилита:

- генерирует новые 24-словные фразы через криптографический генератор случайных чисел;
- использует пустую дополнительную BIP-39 passphrase;
- сохраняет мнемонику, seed hex, account-level xprv/xpub, первый адрес и приватный ключ первого адреса;
- создаёт файл с правами `0600` на POSIX-системах;
- **не перезаписывает существующий файл**;
- не выводит seed phrase и приватные ключи в консоль.

### Что копировать в `data.env`

Для production-профиля:

| Поле в `wallet-secrets.txt` | Переменная приложения |
|---|---|
| `BITCOIN_ACCOUNT_XPUB` в секции `PRODUCTION` | `xpubBit` при `BTC_NETWORK=mainnet` |
| `ETHEREUM_ACCOUNT_XPUB` в секции `PRODUCTION` | `xpubEth` |

Для тестового профиля:

| Поле в `wallet-secrets.txt` | Переменная приложения |
|---|---|
| `BITCOIN_ACCOUNT_XPUB` в секции `TEST` | `xpubBit` при `BTC_NETWORK=testnet4` |
| `ETHEREUM_ACCOUNT_XPUB` в секции `TEST` | `xpubEth` |

**Не копируйте `xprv`, seed phrase или raw private key в `data.env` или на сервер.** Серверу нужны только публичные account-level xpub.

### Пути деривации

| Ключ | Account-level путь | Первый адрес |
|---|---|---|
| BTC mainnet | `m/84'/0'/0'` | `m/84'/0'/0'/0/0` |
| BTC testnet | `m/84'/1'/0'` | `m/84'/1'/0'/0/0` |
| ETH / EVM | `m/44'/60'/0'` | `m/44'/60'/0'/0/0` |

BIP-44 описывает иерархию `purpose'/coin_type'/account'/change/address_index`; Ethereum использует coin type `60'`, Bitcoin — `0'`, Bitcoin testnet — `1'`. См. [BIP-44](https://bitcoin.org/en/bip-0044/) и derivation path в [go-ethereum](https://github.com/ethereum/go-ethereum/blob/master/accounts/hd.go). Адрес EVM вычисляется из secp256k1 public key; один и тот же EVM-адрес можно использовать в совместимых сетях. См. [ethereum.org: accounts](https://ethereum.org/developers/docs/accounts/) и [wallet guide](https://ethereum.org/guides/how-to-use-a-wallet/).

В утилите первый адрес показан для индекса `0`, чтобы можно было сверить derivation path. В текущей базе счётчики новых адресов начинают с индекса `2`, поскольку старый индекс `1` уже мог быть выдан прежней версией приложения. Не ожидайте, что первый заказ после запуска будет использовать именно демонстрационный адрес с индексом `0`.

**Важное ограничение текущего `main.go`:** приложение загружает один `xpubEth` и использует один Ethereum-кошелёк для всех записей в `ETH_NETWORKS`. Поэтому одновременно подключённые mainnet и testnet будут использовать один выбранный ETH адресный набор. Чтобы переключиться между независимыми production и test профилями, поменяйте `xpubEth` в конфигурации процесса. Чтобы одновременно использовать разные ETH xpub по сетям, потребуется расширить конфигурацию и `derivers` в `main.go`.

## Настройка окружения

Скопируйте шаблон и заполните значения:

```bash
cp .env.example data.env
```

Приложение загружает именно `data.env` из текущей рабочей директории. Переменные окружения процесса имеют приоритет: `godotenv.Load` не перезаписывает уже заданные переменные.

### Основные переменные

| Переменная | Назначение | Пример |
|---|---|---|
| `DATABASE_URL` | DSN рабочей PostgreSQL базы | `postgres://user:pass@127.0.0.1:5432/crypto_payments?sslmode=disable` |
| `PG_ADMIN_DSN` | DSN администратора только для `-init-db` | `postgres://postgres:pass@127.0.0.1:5432/postgres?sslmode=disable` |
| `BTC_NETWORK` | `mainnet` или `testnet4` | `mainnet` |
| `xpubBit` | Публичный BTC account xpub/tpub для выбранной Bitcoin сети | `xpub...` / `tpub...` |
| `BTC_API_URL` | Esplora endpoint; если пусто, берётся default для `BTC_NETWORK` | `https://blockstream.info/api` |
| `BTC_CONFIRMATIONS` | Подтверждения BTC для статуса completed | `2` |
| `xpubEth` | Публичный Ethereum account-level xpub для `m/44'/60'/0'` | `xpub...` |
| `ETH_NETWORKS` | Список сетей, разделённый запятыми | `ethereum-mainnet,arbitrum-one` |
| `ETH_CONFIRMATIONS` | Подтверждения EVM по умолчанию | `12` |
| `MAX_OPEN_ORDERS` | Максимум открытых заказов на одну сеть | `200` |
| `ORDER_TTL` | Срок неоплаченного заказа | `24h` |
| `SCAN_INTERVAL` | Интервал обхода заказов | `1m` |
| `GRPC_ADDR` | Адрес gRPC | `127.0.0.1:5003` |
| `GRPC_TOKEN` | Bearer token, минимум 32 символа | случайная строка |
| `GRPC_TLS_CERT` / `GRPC_TLS_KEY` | TLS certificate/key; задаются вместе | пути к PEM-файлам |
| `LOG_DIR` | Каталог логов | `logs` |

Чтобы создать БД под административной учётной записью, задайте `PG_ADMIN_DSN` и выполните `go run . -init-db`. Обычный запуск использует `DATABASE_URL` и не должен работать с административными правами PostgreSQL.

Секрет gRPC можно создать так:

```bash
openssl rand -hex 32
```

Без TLS сервер разрешает только loopback-адрес (`127.0.0.1`, `localhost` или loopback IPv6). Для прослушивания внешнего интерфейса задайте одновременно `GRPC_TLS_CERT` и `GRPC_TLS_KEY`.

## Настройка Ethereum/EVM-сетей

`ETH_NETWORKS` — обязательный список. Для каждого имени сети приложение преобразует имя в env slug: верхний регистр, `-` и пробелы заменяются на `_`.

Пример: `arbitrum-one` -> `ETH_ARBITRUM_ONE_`.

Для каждой сети обязательны:

```env
ETH_<SLUG>_CHAIN_ID=42161
ETH_<SLUG>_RPC_URL=https://rpc-provider.example
```

Можно указать резервные RPC endpoints через запятую:

```env
ETH_ARBITRUM_ONE_RPC_URLS=https://rpc1.example,https://rpc2.example
```

Дополнительные параметры:

| Переменная | Значение |
|---|---|
| `ETH_<SLUG>_NATIVE_SYMBOL` | Символ native-актива, по умолчанию `ETH` |
| `ETH_<SLUG>_CONFIRMATIONS` | Индивидуальный override подтверждений |
| `ETH_<SLUG>_START_BLOCK` | Начальный блок сканирования при первой регистрации; отсутствие означает старт с текущего tip |
| `ETH_<SLUG>_FINALITY_TAG` | Пусто, `safe` или `finalized`, если RPC поддерживает тег |
| `ETH_<SLUG>_TRACE_INTERNAL_TRANSFERS` | `true`/`false`; требует trace API, по умолчанию выключено |
| `ETH_<SLUG>_TOKENS` | JSON-массив контрактов ERC-20 для этой сети |

Пример Ethereum mainnet + Arbitrum + Base:

```env
ETH_NETWORKS=ethereum-mainnet,arbitrum-one,base-mainnet
ETH_CONFIRMATIONS=12

ETH_ETHEREUM_MAINNET_CHAIN_ID=1
ETH_ETHEREUM_MAINNET_RPC_URL=https://YOUR_ETHEREUM_RPC
ETH_ETHEREUM_MAINNET_NATIVE_SYMBOL=ETH
ETH_ETHEREUM_MAINNET_TOKENS=[]

ETH_ARBITRUM_ONE_CHAIN_ID=42161
ETH_ARBITRUM_ONE_RPC_URL=https://YOUR_ARBITRUM_RPC
ETH_ARBITRUM_ONE_NATIVE_SYMBOL=ETH
ETH_ARBITRUM_ONE_TOKENS=[]

ETH_BASE_MAINNET_CHAIN_ID=8453
ETH_BASE_MAINNET_RPC_URL=https://YOUR_BASE_RPC
ETH_BASE_MAINNET_NATIVE_SYMBOL=ETH
ETH_BASE_MAINNET_TOKENS=[]
```

Для Sepolia (пример тестовой EVM-сети) используйте отдельную конфигурацию:

```env
ETH_NETWORKS=ethereum-sepolia
ETH_CONFIRMATIONS=2
ETH_ETHEREUM_SEPOLIA_CHAIN_ID=11155111
ETH_ETHEREUM_SEPOLIA_RPC_URL=https://YOUR_SEPOLIA_RPC
ETH_ETHEREUM_SEPOLIA_NATIVE_SYMBOL=ETH
ETH_ETHEREUM_SEPOLIA_TOKENS=[]
```

Замените RPC placeholder на URL вашего провайдера. Монитор проверяет фактический chain ID endpoint и завершает сканирование ошибкой при несовпадении с настроенным `CHAIN_ID`.

### ERC-20

Контракты токенов задаются отдельно для каждой EVM-сети. Пример формата:

```env
ETH_ETHEREUM_MAINNET_TOKENS='[{"Address":"0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48","Symbol":"USDC","Decimals":6}]'
```

Монитор отслеживает только перечисленные контракты. В заказе `Asset` должен соответствовать нативному символу сети, символу настроенного токена или адресу его контракта. `TokenAddress` и token metadata сохраняются в платежной записи.

## Маршрутизация товаров

Текущий protobuf `CryptoBuyRequest` не передаёт произвольную сеть как отдельный параметр. Сеть выбирается сервером по названию товара:

- `Подписка.BTC` по умолчанию использует `BTC_NETWORK`;
- `Подписка.ETH` по умолчанию использует первую сеть из `ETH_NETWORKS`;
- `PURCHASE_NETWORKS` переопределяет сеть для отдельного товара;
- `PURCHASE_ASSETS` переопределяет актив для отдельного товара.

Пример направления ETH-покупки в Arbitrum:

```env
PURCHASE_NETWORKS='{"Подписка.ETH":"arbitrum-one"}'
PURCHASE_ASSETS='{"Подписка.ETH":"ETH"}'
```

Для Polygon можно настроить `ETH_POLYGON_MAINNET_NATIVE_SYMBOL=MATIC` и указать `PURCHASE_ASSETS='{"Подписка.ETH":"MATIC"}'`, если сеть и актив соответствующим образом добавлены в конфигурацию.

Имя сети в `PURCHASE_NETWORKS` должно в точности соответствовать одному из значений `ETH_NETWORKS` или имени Bitcoin-сети в базе. Ключ JSON должен в точности соответствовать имени товара в серверном `catalog`.

### Важная проверка цены товара

`servFunc` хранит сумму в `product.AmountAtomic`, то есть в минимальных единицах актива:

- BTC: 1 BTC = 100 000 000 satoshi;
- ETH: 1 ETH = 10^18 wei;
- ERC-20: количество единиц зависит от `decimals` токена.

В текущем каталоге демонстрационное значение `AmountAtomic` равно `2000` и для BTC, и для ETH. Это означает **2000 сатоши для BTC, но только 2000 wei для ETH**. Перед production обязательно установите реальные суммы в `servFunc/catalog` в минимальных единицах соответствующего актива. Не используйте `float64` для денежной арифметики.

## База данных

При обычном запуске `database.Connect` подключается к PostgreSQL и выполняет `Migrate`.

Основные таблицы:

- `payment_orders` — заказ, сеть, актив, адрес, ожидаемая сумма, derivation index, статус;
- `payment_transactions` — обнаруженные платежные события, сумма, event key, актив и metadata ERC-20;
- `evm_network_checkpoints` — состояние курсоров и история блоков, необходимые для продолжения сканирования и обнаружения reorg.

Индекс адреса выдаётся последовательно и изолированно по сети, чтобы Bitcoin, Ethereum mainnet, Arbitrum и другие EVM-сети не расходовали общий индекс адресов друг друга.

Если при обновлении используется уже существующая БД, `Migrate` должен выполниться на ней до запуска мониторов. Перед production-миграцией сделайте резервную копию PostgreSQL.

## Запуск

### 1. Настройте окружение

```bash
cp .env.example data.env
# Отредактируйте data.env: DSN, xpub, RPC endpoints и GRPC_TOKEN
```

### 2. Создайте базу данных один раз

```bash
go run . -init-db
```

Для этой команды требуется `PG_ADMIN_DSN` с правами на создание базы.

### 3. Запустите сервер

```bash
go run .
```

Сборка бинарного файла:

```bash
go build -o crypto-server .
./crypto-server
```

Сервер логирует выбранную Bitcoin-сеть, все EVM-сети, chain IDs, количество RPC endpoints, подтверждения и интервал мониторинга. Не выводите seed phrase/xprv/приватные ключи в логи.

## Тесты и статический анализ

Запускайте из корня репозитория, где находится `go.mod`:

```bash
gofmt -w .
go test ./...
go test -race ./...
go test ./... -cover
go vet ./...
```

Тесты `bitcoinmonitor` и `ethereummonitor` должны использовать mock HTTP/RPC handlers, а не реальные публичные сети. Тесты `database` могут проверять преобразование сумм и валидацию без подключения к реальной production БД; миграции и SQL поведение дополнительно проверяйте на отдельной тестовой PostgreSQL базе.

Для генератора ключей:

```bash
go test ./cmd/walletgen
```

Утилита создаёт новые секреты каждый запуск, поэтому никогда не используйте её вывод в CI логах или в открытом каталоге артефактов.

## Безопасность

1. Генерируйте wallet secrets на доверенной машине без сети или на отдельной офлайн-системе. Не отправляйте `wallet-secrets.txt`, мнемоники, xprv, WIF или raw private keys в чат, почту, облачный диск или git.
2. Генератор сохраняет файл в plaintext ради читаемого резервного копирования. Права `0600` — дополнительная мера, но **не шифрование**. Храните файл на зашифрованном диске/томе или в физически защищённом offline backup.
3. Сделайте резервную копию мнемоники на надёжном носителе и проверьте восстановление на пустом тестовом кошельке до перевода значительных средств.
4. На сервер помещайте только `xpubBit` и `xpubEth`. Никогда не помещайте туда `xprv`, seed phrase или приватный ключ.
5. `xpub` не позволяет подписывать транзакции, но раскрывает все публичные адреса соответствующей ветки и историю их использования. Ограничьте доступ к `data.env` и серверным логам.
6. Не коммитьте `data.env`, `wallet-secrets.txt`, приватные ключи и TLS private key. Добавьте их в `.gitignore`.
7. Используйте HTTPS RPC и защищайте API tokens провайдера. Не отключайте проверку chain ID.
8. Для внешнего gRPC listener обязательно включайте TLS. Используйте отдельный случайный `GRPC_TOKEN`.
9. Сначала проводите тестовые платежи на тестовых сетях. Проверяйте chain ID, адрес, актив/контракт, decimals, сумму в atomic units и корректность статуса заказа.
10. Перед приёмом платежей проверьте политику возврата/переплаты и действия приложения при reorg. `reorged` — сигнал для отмены/пересмотра ранее зачисленного события, а не просто ещё одно подтверждение.

## Важные ограничения текущей версии

- В процессе используется один `xpubEth` для всех EVM-сетей. Раздельные ETH-кошельки для mainnet/testnet одновременно не поддерживаются без доработки конфигурации.
- Текущий gRPC protobuf не передаёт сеть напрямую. Маршрутизация выполняется через серверный каталог и JSON mapping.
- Текущий каталог товаров демонстрационный. Значения `AmountAtomic` обязательно пересчитать для реальных цен и decimals активов.
- Внутренние ETH-переводы через trace API зависят от возможностей RPC-провайдера и могут увеличить нагрузку.
- Тесты подтверждают поведение тестируемых модулей, но не заменяют end-to-end проверку с реальным RPC провайдером, PostgreSQL и тестовыми платежами.
