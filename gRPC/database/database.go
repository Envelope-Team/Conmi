package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"Server/cryptowallet/data"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store — основное хранилище проекта.
type Store struct {
	pool *pgxpool.Pool
}

// Order — заказ на оплату.
type Order struct {
	OrderID              string
	UserID               string
	Network              string
	Asset                string
	Address              string
	ExpectedAmountAtomic string
	// Индекс, по которому из xpub выведен адрес заказа. Уникален для каждого
	// заказа, поэтому адреса никогда не повторяются.
	DerivationIndex int64
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Payment — обнаруженная блокчейн-транзакция
// или отдельное событие перевода.
type Payment struct {
	ID         int64
	Network    string
	TxID       string
	EventIndex int64
	// EventKey uniquely identifies a blockchain event within a transaction.
	// For Bitcoin it is typically "vout:<index>"; for EVM it is Payment.ID,
	// which distinguishes native, ERC-20 and internal trace events.
	EventKey      string
	OrderID       string
	Address       string
	Asset         string
	TokenAddress  string
	TokenSymbol   string
	TokenDecimals int16
	AmountAtomic  string
	Confirmations int64
	BlockHeight   int64
	Status        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Проверяем имя базы данных.
// Разрешаем только буквы, цифры и подчёркивания.
func validDatabaseName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	for i, r := range name {
		valid := r == '_' ||
			(r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(i > 0 && r >= '0' && r <= '9')

		if !valid {
			return false
		}
	}

	return true
}

// Создание новой базы данных.
// adminDSN должен подключаться к уже существующей БД,
// например к стандартной базе postgres.
func CreateDatabase(
	ctx context.Context,
	adminDSN string,
	dbName string,
) error {

	if !validDatabaseName(dbName) {
		return fmt.Errorf("invalid database name")
	}

	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer conn.Close(context.Background())

	var exists bool

	err = conn.QueryRow(
		ctx,
		`SELECT EXISTS (
			SELECT 1 FROM pg_database WHERE datname = $1
		)`,
		dbName,
	).Scan(&exists)

	if err != nil {
		return err
	}

	if exists {
		return nil
	}

	// dbName предварительно проверен и содержит
	// только разрешённые символы.
	_, err = conn.Exec(
		ctx,
		"CREATE DATABASE "+dbName,
	)

	if err != nil {
		var pgErr *pgconn.PgError

		// Другая копия приложения могла создать БД
		// одновременно с этим запросом.
		if errors.As(err, &pgErr) &&
			pgErr.Code == "42P04" {
			return nil
		}

		return fmt.Errorf("create database: %w", err)
	}

	return nil
}

// Преобразуем целочисленную сумму в PostgreSQL NUMERIC.
// Не используем float64, чтобы не терять точность.
func parseAtomic(value string) (pgtype.Numeric, error) {
	if value == "" {
		return pgtype.Numeric{}, fmt.Errorf("empty amount")
	}

	for _, r := range value {
		if r < '0' || r > '9' {
			return pgtype.Numeric{}, fmt.Errorf(
				"amount must contain only digits",
			)
		}
	}

	n := pgtype.Numeric{}

	if err := n.Scan(value); err != nil {
		return pgtype.Numeric{}, fmt.Errorf(
			"invalid atomic amount: %w",
			err,
		)
	}

	return n, nil
}

// Подключение к нашей базе данных.
func Open(
	ctx context.Context,
	dsn string,
) (*Store, error) {

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	// Максимальное количество соединений.
	cfg.MaxConns = 10

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf(
			"database ping: %w",
			err,
		)
	}

	return &Store{
		pool: pool,
	}, nil
}

// Закрытие пула соединений.
func (s *Store) Close() {
	s.pool.Close()
}

// Создание таблиц.
func (s *Store) Migrate(ctx context.Context) error {

	ordersSQL := `
	CREATE TABLE IF NOT EXISTS payment_orders (
		order_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,

		network TEXT NOT NULL,
		asset TEXT NOT NULL,
		address TEXT NOT NULL,

		expected_amount_atomic NUMERIC(78,0) NOT NULL
			CHECK (expected_amount_atomic > 0),

		status TEXT NOT NULL DEFAULT 'waiting'
			CHECK (
				status IN (
					'waiting',
					'detected',
					'confirming',
					'completed',
					'underpaid',
					'expired',
					'cancelled'
				)
			),

		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)
	`

	_, err := s.pool.Exec(ctx, ordersSQL)
	if err != nil {
		return fmt.Errorf("create payment_orders: %w", err)
	}

	paymentsSQL := `
	CREATE TABLE IF NOT EXISTS payment_transactions (
		id BIGSERIAL PRIMARY KEY,

		network TEXT NOT NULL,
		txid TEXT NOT NULL,
		event_index BIGINT NOT NULL,
		event_key TEXT NOT NULL DEFAULT '',

		order_id TEXT NOT NULL
			REFERENCES payment_orders(order_id),

		address TEXT NOT NULL,
		asset TEXT NOT NULL DEFAULT '',
		token_address TEXT NOT NULL DEFAULT '',
		token_symbol TEXT NOT NULL DEFAULT '',
		token_decimals SMALLINT NOT NULL DEFAULT 0 CHECK (token_decimals BETWEEN 0 AND 255),
		amount_atomic NUMERIC(78,0) NOT NULL
			CHECK (amount_atomic > 0),

		confirmations BIGINT NOT NULL DEFAULT 0,
		block_height BIGINT NOT NULL DEFAULT 0,

		status TEXT NOT NULL,

		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)
	`

	_, err = s.pool.Exec(ctx, paymentsSQL)
	if err != nil {
		return fmt.Errorf(
			"create payment_transactions: %w",
			err,
		)
	}

	// Extend existing databases without discarding saved Bitcoin payments.
	// The old UNIQUE(network, txid, event_index) constraint cannot distinguish
	// an EVM native transfer from an ERC-20 log with the same numeric index.
	// event_key provides a stable identity for every kind of event.
	paymentMigrations := []string{
		`ALTER TABLE payment_transactions ADD COLUMN IF NOT EXISTS event_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE payment_transactions ADD COLUMN IF NOT EXISTS asset TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE payment_transactions ADD COLUMN IF NOT EXISTS token_address TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE payment_transactions ADD COLUMN IF NOT EXISTS token_symbol TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE payment_transactions ADD COLUMN IF NOT EXISTS token_decimals SMALLINT NOT NULL DEFAULT 0`,
		`UPDATE payment_transactions SET event_key = 'legacy:' || event_index::TEXT WHERE event_key = ''`,
		`ALTER TABLE payment_transactions DROP CONSTRAINT IF EXISTS payment_transactions_network_txid_event_index_key`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_payment_event_key ON payment_transactions(network, txid, event_key)`,
		`CREATE TABLE IF NOT EXISTS evm_network_checkpoints (
			network TEXT PRIMARY KEY,
			checkpoint JSONB NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
	}
	for _, query := range paymentMigrations {
		if _, err := s.pool.Exec(ctx, query); err != nil {
			return fmt.Errorf("payment/checkpoint migration: %w", err)
		}
	}

	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_orders_status
		 ON payment_orders(status)`,

		`CREATE INDEX IF NOT EXISTS idx_orders_address
		 ON payment_orders(network, address)`,

		`CREATE INDEX IF NOT EXISTS idx_transactions_order
		 ON payment_transactions(order_id)`,

		`CREATE INDEX IF NOT EXISTS idx_orders_user
		 ON payment_orders(user_id, status)`,
	}

	for _, query := range indexes {
		if _, err := s.pool.Exec(ctx, query); err != nil {
			return err
		}
	}

	// Уникальные адреса оплаты.
	// Раньше все заказы получали адрес с индексом 1. Платёж нельзя было
	// привязать к заказу, и любой старый перевод на этот адрес «оплачивал»
	// новые заказы. Теперь индекс выделяется атомарным UPSERT-счётчиком отдельно
	// для каждой сети. Это не позволяет заказам в одной сети расходовать gap
	// limit адресов другого кошелька/сети. Уникальные ограничения на индекс и
	// адрес — дополнительная защита от повторной выдачи.
	// Счётчики начинаются с 2, потому что индекс 1 уже использовался старым кодом.
	addressSQL := []string{
		// Keep the legacy sequence for compatibility with older application versions.
		`CREATE SEQUENCE IF NOT EXISTS address_index_seq START WITH 2 MAXVALUE 2147483647`,
		`ALTER TABLE payment_orders ADD COLUMN IF NOT EXISTS derivation_index BIGINT`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_orders_derivation ON payment_orders(network, derivation_index)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_orders_address ON payment_orders(network, address)`,
		// Independent counters prevent BTC orders from consuming ETH derivation
		// indexes (and vice versa). EVM chains also have separate counters because
		// the same Ethereum address is valid on each chain independently.
		`CREATE TABLE IF NOT EXISTS address_index_counters (
			network TEXT PRIMARY KEY,
			next_index BIGINT NOT NULL CHECK (next_index BETWEEN 2 AND 2147483648)
		)`,
		`INSERT INTO address_index_counters(network, next_index)
		 SELECT network, GREATEST(COALESCE(MAX(derivation_index), 1) + 1, 2)
		 FROM payment_orders WHERE derivation_index IS NOT NULL GROUP BY network
		 ON CONFLICT (network) DO UPDATE
		 SET next_index = GREATEST(address_index_counters.next_index, EXCLUDED.next_index)`,
	}
	for _, query := range addressSQL {
		if _, err := s.pool.Exec(ctx, query); err != nil {
			return fmt.Errorf("address uniqueness: %w", err)
		}
	}

	return nil
}

// CreateOrderWithAddress выдаёт заказу новый индекс адреса, выводит по нему
// адрес функцией derive и сохраняет заказ. Возвращает сохранённый заказ.
// Если вывод адреса или запись не удались, индекс просто пропускается
// (последовательность не откатывается), и адрес не будет выдан никому.
func (s *Store) CreateOrderWithAddress(
	ctx context.Context,
	o Order,
	derive func(index uint32) (string, error),
) (Order, error) {
	if o.Network == "" {
		return Order{}, fmt.Errorf("network is required to allocate an address index")
	}
	var index int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO address_index_counters(network, next_index)
		VALUES ($1, 3)
		ON CONFLICT (network) DO UPDATE
		SET next_index = address_index_counters.next_index + 1
		WHERE address_index_counters.next_index < 2147483648
		RETURNING next_index - 1`, o.Network).Scan(&index); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, fmt.Errorf("address derivation index exhausted for network %s", o.Network)
		}
		return Order{}, fmt.Errorf("allocate address index for network %s: %w", o.Network, err)
	}
	if index < 2 || index >= 2147483648 {
		return Order{}, fmt.Errorf("allocated address index %d is outside the supported range", index)
	}
	address, err := derive(uint32(index))
	if err != nil {
		return Order{}, fmt.Errorf("derive address: %w", err)
	}
	o.Address = address
	o.DerivationIndex = index
	if err := s.CreateOrder(ctx, &o); err != nil {
		return Order{}, err
	}
	return o, nil
}

// Добавление нового заказа.
// Указатель нужен, чтобы вызывающий получил created_at/updated_at из RETURNING.
// Раньше заказ передавался по значению, и Scan писал даты в копию.
func (s *Store) CreateOrder(
	ctx context.Context,
	o *Order,
) error {

	if o.OrderID == "" ||
		o.UserID == "" ||
		o.Network == "" ||
		o.Asset == "" ||
		o.Address == "" {
		return fmt.Errorf("required order fields are missing")
	}

	amount, err := parseAtomic(o.ExpectedAmountAtomic)
	if err != nil {
		return err
	}

	query := `
	INSERT INTO payment_orders (
		order_id,
		user_id,
		network,
		asset,
		address,
		expected_amount_atomic,
		derivation_index
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	RETURNING created_at, updated_at
	`

	// Заказы без индекса (DerivationIndex == 0) сохраняются с NULL.
	var derivation *int64
	if o.DerivationIndex > 0 {
		derivation = &o.DerivationIndex
	}

	return s.pool.QueryRow(
		ctx,
		query,
		o.OrderID,
		o.UserID,
		o.Network,
		o.Asset,
		o.Address,
		amount,
		derivation,
	).Scan(
		&o.CreatedAt,
		&o.UpdatedAt,
	)
}

// Получение заказа по ID.
func (s *Store) GetOrder(
	ctx context.Context,
	orderID string,
) (*Order, error) {

	var o Order
	err := scanOrder(s.pool.QueryRow(ctx, `SELECT `+orderColumns+`
	FROM payment_orders
	WHERE order_id = $1`, orderID), &o)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// Статусы, при которых заказ ещё ждёт денег и его адрес нужно проверять.
// underpaid тоже здесь: недостающую сумму можно доплатить.
const openStatuses = `('waiting', 'detected', 'confirming', 'underpaid')`

const orderColumns = `
	order_id,
	user_id,
	network,
	asset,
	address,
	expected_amount_atomic::TEXT,
	COALESCE(derivation_index, 0),
	status,
	created_at,
	updated_at`

func scanOrder(row pgx.Row, o *Order) error {
	return row.Scan(
		&o.OrderID,
		&o.UserID,
		&o.Network,
		&o.Asset,
		&o.Address,
		&o.ExpectedAmountAtomic,
		&o.DerivationIndex,
		&o.Status,
		&o.CreatedAt,
		&o.UpdatedAt,
	)
}

// ListWaitingOrders возвращает открытые заказы сети network (см. openStatuses).
// Монитор платежей берёт список отсюда на каждом проходе, поэтому после
// перезапуска сервера отслеживание продолжается. Раньше очередь жила только
// в памяти и терялась при перезапуске.
func (s *Store) ListWaitingOrders(
	ctx context.Context,
	network string,
) ([]Order, error) {

	rows, err := s.pool.Query(ctx, `SELECT `+orderColumns+`
	FROM payment_orders
	WHERE network = $1 AND status IN `+openStatuses+`
	ORDER BY created_at`, network)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// FindOpenOrder возвращает открытый заказ пользователя на ту же сумму, если
// он есть, иначе (nil, nil). Повторный запрос того же товара получает прежний
// адрес, а не расходует новый индекс.
func (s *Store) FindOpenOrder(
	ctx context.Context,
	userID, network, asset, amountAtomic string,
) (*Order, error) {

	amount, err := parseAtomic(amountAtomic)
	if err != nil {
		return nil, err
	}
	var o Order
	err = scanOrder(s.pool.QueryRow(ctx, `SELECT `+orderColumns+`
	FROM payment_orders
	WHERE user_id = $1 AND network = $2 AND asset = $3
		AND expected_amount_atomic = $4 AND status IN `+openStatuses+`
	ORDER BY created_at DESC
	LIMIT 1`, userID, network, asset, amount), &o)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// CountOpenOrders возвращает число открытых заказов сети network.
func (s *Store) CountOpenOrders(ctx context.Context, network string) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_orders
	WHERE network = $1 AND status IN `+openStatuses, network).Scan(&n)
	return n, err
}

// ExpireOrders переводит в expired заказы, по которым за ttl не пришла полная
// сумма (waiting и underpaid). Заказы с найденной полной суммой (detected,
// confirming) не истекают никогда. Возвращает число истёкших заказов.
func (s *Store) ExpireOrders(ctx context.Context, network string, ttl time.Duration) (int64, error) {
	if ttl <= 0 {
		return 0, fmt.Errorf("ttl must be positive")
	}
	res, err := s.pool.Exec(ctx, `UPDATE payment_orders
	SET status = 'expired', updated_at = NOW()
	WHERE network = $1 AND status IN ('waiting', 'underpaid')
		AND created_at < NOW() - make_interval(secs => $2)`,
		network, ttl.Seconds())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// Изменение статуса заказа.
func (s *Store) UpdateOrderStatus(
	ctx context.Context,
	orderID string,
	status string,
) error {

	allowed := map[string]bool{
		"waiting":    true,
		"detected":   true,
		"confirming": true,
		"completed":  true,
		"underpaid":  true,
		"expired":    true,
		"cancelled":  true,
	}

	if !allowed[status] {
		return fmt.Errorf("invalid order status")
	}

	result, err := s.pool.Exec(
		ctx,
		`UPDATE payment_orders
		 SET status = $2, updated_at = NOW()
		 WHERE order_id = $1`,
		orderID,
		status,
	)

	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("order not found: %s", orderID)
	}

	return nil
}

// Сохранение найденной блокчейн-транзакции.
// При повторном обнаружении обновляем её статус,
// но не создаём дублирующую запись.
func (s *Store) SavePayment(
	ctx context.Context,
	p Payment,
) (int64, error) {
	if p.Network == "" || p.TxID == "" || p.OrderID == "" || p.Address == "" {
		return 0, fmt.Errorf("required payment fields are missing")
	}
	if p.EventIndex < 0 || p.Confirmations < 0 || p.BlockHeight < 0 {
		return 0, fmt.Errorf("invalid payment numeric fields")
	}
	amount, err := parseAtomic(p.AmountAtomic)
	if err != nil {
		return 0, err
	}
	if p.EventKey == "" {
		p.EventKey = fmt.Sprintf("legacy:%d", p.EventIndex)
	}
	if p.Asset == "" {
		if p.TokenSymbol != "" {
			p.Asset = p.TokenSymbol
		} else {
			p.Asset = "native"
		}
	}

	query := `
	INSERT INTO payment_transactions (
		network, txid, event_index, event_key, order_id, address,
		asset, token_address, token_symbol, token_decimals,
		amount_atomic, confirmations, block_height, status
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	ON CONFLICT (network, txid, event_key)
	DO UPDATE SET
		confirmations = EXCLUDED.confirmations,
		block_height = EXCLUDED.block_height,
		status = EXCLUDED.status,
		asset = EXCLUDED.asset,
		token_address = EXCLUDED.token_address,
		token_symbol = EXCLUDED.token_symbol,
		token_decimals = EXCLUDED.token_decimals,
		updated_at = NOW()
	WHERE payment_transactions.order_id = EXCLUDED.order_id
	  AND payment_transactions.address = EXCLUDED.address
	  AND payment_transactions.amount_atomic = EXCLUDED.amount_atomic
	RETURNING id`

	var id int64
	err = s.pool.QueryRow(
		ctx, query,
		p.Network, p.TxID, p.EventIndex, p.EventKey, p.OrderID, p.Address,
		p.Asset, p.TokenAddress, p.TokenSymbol, p.TokenDecimals,
		amount, p.Confirmations, p.BlockHeight, p.Status,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("transaction already exists with different payment data")
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Получение всех транзакций конкретного заказа.
func (s *Store) ListPaymentsByOrder(
	ctx context.Context,
	orderID string,
) ([]Payment, error) {

	query := `
	SELECT
		id,
		network,
		txid,
		event_index,
		event_key,
		order_id,
		address,
		asset,
		token_address,
		token_symbol,
		token_decimals,
		amount_atomic::TEXT,
		confirmations,
		block_height,
		status,
		created_at,
		updated_at
	FROM payment_transactions
	WHERE order_id = $1
	ORDER BY created_at
	`

	rows, err := s.pool.Query(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payments []Payment

	for rows.Next() {
		var p Payment

		err := rows.Scan(
			&p.ID,
			&p.Network,
			&p.TxID,
			&p.EventIndex,
			&p.EventKey,
			&p.OrderID,
			&p.Address,
			&p.Asset,
			&p.TokenAddress,
			&p.TokenSymbol,
			&p.TokenDecimals,
			&p.AmountAtomic,
			&p.Confirmations,
			&p.BlockHeight,
			&p.Status,
			&p.CreatedAt,
			&p.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		payments = append(payments, p)
	}

	return payments, rows.Err()
}

// SaveNetworkCheckpoint persists one EVM network's scan cursor and reorg state.
func (s *Store) SaveNetworkCheckpoint(ctx context.Context, checkpoint data.NetworkCheckpoint) error {
	if checkpoint.Network == "" {
		return fmt.Errorf("checkpoint network is required")
	}
	encoded, err := json.Marshal(checkpoint)
	if err != nil {
		return fmt.Errorf("encode EVM checkpoint: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO evm_network_checkpoints(network, checkpoint, updated_at)
		VALUES ($1, $2::jsonb, NOW())
		ON CONFLICT (network) DO UPDATE
		SET checkpoint = EXCLUDED.checkpoint, updated_at = NOW()`,
		checkpoint.Network, string(encoded))
	if err != nil {
		return fmt.Errorf("save EVM checkpoint %s: %w", checkpoint.Network, err)
	}
	return nil
}

// LoadNetworkCheckpoints restores the persisted EVM scan state for all networks.
func (s *Store) LoadNetworkCheckpoints(ctx context.Context) ([]data.NetworkCheckpoint, error) {
	rows, err := s.pool.Query(ctx, `SELECT checkpoint FROM evm_network_checkpoints ORDER BY network`)
	if err != nil {
		return nil, fmt.Errorf("load EVM checkpoints: %w", err)
	}
	defer rows.Close()
	var result []data.NetworkCheckpoint
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var checkpoint data.NetworkCheckpoint
		if err := json.Unmarshal(raw, &checkpoint); err != nil {
			return nil, fmt.Errorf("decode EVM checkpoint: %w", err)
		}
		result = append(result, checkpoint)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// Prepare создаёт базу данных под учётной записью администратора.
//
// Раньше InitDB делал это при КАЖДОМ запуске: сервис постоянно держал DSN
// с правами на создание баз (PG_ADMIN_DSN). Если сервис взломают, такие
// права дают доступ ко всем базам кластера. Теперь это отдельная разовая
// команда (флаг -init-db), а обычный запуск подключается только к своей базе.
func Prepare(ctx context.Context, adminDSN string) error {
	if adminDSN == "" {
		return fmt.Errorf("PG_ADMIN_DSN не задан")
	}
	return CreateDatabase(ctx, adminDSN, "crypto_payments")
}

// Connect подключается к рабочей базе и создаёт таблицы.
//
// Раньше ошибка миграции подменялась сообщением «Таблица уже существует»,
// и сервер продолжал работу с неполной схемой. Таблицы создаются с
// IF NOT EXISTS, так что любая ошибка здесь — настоящая, и её нужно вернуть.
func Connect(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, fmt.Errorf("DATABASE_URL не задан")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}
