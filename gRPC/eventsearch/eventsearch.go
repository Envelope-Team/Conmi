package eventsearch

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"Server/cryptowallet/bitcoinmonitor"
	"Server/database"
	"Server/logging"
)

type EventType string

const (
	EventNewOrder EventType = "NewOrder"
	EventNewEdit  EventType = "NewEdit"
)

// Result — ответ обработчика на событие.
type Result struct {
	Order database.Order
	Err   error
}

// Event — событие для обработчика. В Reply обработчик вернёт результат;
// вызывающий выдаёт чек только после успешной записи заказа в базу.
type Event struct {
	Type   EventType
	UserID string
	Data   any
	Reply  chan<- Result
}

var (
	// ErrBusy — очередь событий заполнена.
	ErrBusy = errors.New("event queue is full")
	// ErrTooManyOrders — открытых заказов больше, чем MaxOpenOrders.
	ErrTooManyOrders = errors.New("too many open orders")
)

// Store — то, что обработчику нужно от базы данных (*database.Store).
type Store interface {
	CreateOrderWithAddress(ctx context.Context, o database.Order, derive func(uint32) (string, error)) (database.Order, error)
	FindOpenOrder(ctx context.Context, userID, network, asset, amountAtomic string) (*database.Order, error)
	CountOpenOrders(ctx context.Context, network string) (int64, error)
	ListWaitingOrders(ctx context.Context, network string) ([]database.Order, error)
	SavePayment(ctx context.Context, p database.Payment) (int64, error)
	UpdateOrderStatus(ctx context.Context, orderID, status string) error
	ExpireOrders(ctx context.Context, network string, ttl time.Duration) (int64, error)
}

// Scanner — то, что обработчику нужно от монитора (*bitcoinmonitor.Monitor).
type Scanner interface {
	TipHeight(ctx context.Context) (int64, error)
	ScanAddress(ctx context.Context, address string, tipHeight int64) ([]bitcoinmonitor.Payment, error)
}

// Options — настройки обработчика и монитора платежей.
type Options struct {
	// Сеть, заказы которой отслеживаются (cryptowallet.Network.Name).
	Network string
	// Предел открытых заказов. Каждый заказ расходует новый адрес кошелька;
	// неоплаченные адреса подряд выходят за gap limit кошелька продавца, и
	// он перестаёт видеть поступления. Предел также ограничивает число
	// запросов к Esplora на каждом проходе.
	MaxOpenOrders int64
	// Через сколько неоплаченный заказ становится expired.
	OrderTTL time.Duration
	// Как часто проверять адреса открытых заказов.
	ScanInterval time.Duration
}

type EventHandler struct {
	events chan Event
	derive func(index uint32) (string, error)
	db     Store
	opt    Options
}

// NewEventHandler создаёт обработчик. derive выводит адрес оплаты по индексу
// (cryptowallet.Wallet.BTCAddress).
func NewEventHandler(derive func(index uint32) (string, error)) *EventHandler {
	return &EventHandler{
		events: make(chan Event, 100),
		derive: derive,
	}
}

// Publish ставит событие в очередь. При полной очереди сразу возвращает
// ErrBusy (клиент получит Unavailable), при отмене запроса — ctx.Err().
func (e *EventHandler) Publish(ctx context.Context, event Event) error {
	select {
	case e.events <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrBusy
	}
}

// Start запускает обработчик событий и монитор платежей. Обе горутины
// останавливаются при отмене ctx.
func (e *EventHandler) Start(ctx context.Context, db Store, m Scanner, opt Options) error {
	if db == nil || m == nil || opt.Network == "" || opt.MaxOpenOrders < 1 ||
		opt.OrderTTL <= 0 || opt.ScanInterval <= 0 {
		return fmt.Errorf("eventsearch: неполная конфигурация")
	}
	e.db, e.opt = db, opt
	go e.watch(ctx, m)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-e.events:
				e.handle(ctx, event)
			}
		}
	}()
	return nil
}

// handle обрабатывает события строго по одному, поэтому проверка открытых
// заказов и создание нового не гонятся друг с другом.
func (e *EventHandler) handle(ctx context.Context, event Event) {
	var result Result
	switch event.Type {
	case EventNewOrder:
		order, ok := event.Data.(database.Order)
		if !ok {
			result.Err = errors.New("invalid event data type")
			log.Printf("NewOrder: неожиданный тип данных %T", event.Data)
			break
		}
		result.Order, result.Err = e.createOrder(ctx, order)
		if result.Err != nil && !errors.Is(result.Err, ErrTooManyOrders) {
			logging.WriteLog(result.Err, "Ошибка создания заказа "+order.OrderID)
		}
	default:
		result.Err = errors.New("unknown event type")
	}
	if event.Reply != nil {
		// Reply создаётся с буфером 1, поэтому отправка не блокирует
		// обработчик, даже если вызывающий уже не ждёт (истёк таймаут).
		select {
		case event.Reply <- result:
		default:
		}
	}
}

func (e *EventHandler) createOrder(ctx context.Context, order database.Order) (database.Order, error) {
	// Повторный запрос того же товара тем же пользователем получает прежний
	// открытый заказ и прежний адрес, а не расходует новый индекс кошелька.
	existing, err := e.db.FindOpenOrder(ctx, order.UserID, order.Network, order.Asset, order.ExpectedAmountAtomic)
	if err != nil {
		return database.Order{}, fmt.Errorf("find open order: %w", err)
	}
	if existing != nil {
		return *existing, nil
	}
	n, err := e.db.CountOpenOrders(ctx, order.Network)
	if err != nil {
		return database.Order{}, fmt.Errorf("count open orders: %w", err)
	}
	if n >= e.opt.MaxOpenOrders {
		return database.Order{}, ErrTooManyOrders
	}
	return e.db.CreateOrderWithAddress(ctx, order, e.derive)
}

// watch проверяет платежи сразу при старте, а затем раз в ScanInterval.
func (e *EventHandler) watch(ctx context.Context, m Scanner) {
	ticker := time.NewTicker(e.opt.ScanInterval)
	defer ticker.Stop()
	for {
		e.scanOnce(ctx, m)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// scanOnce — один проход монитора.
//
// Раньше открытые заказы хранились в срезе в памяти без блокировки (гонка с
// обработчиком), терялись при перезапуске, а результат проверки только
// печатался в терминал: статус заказа в базе не менялся никогда. Платёж
// сопоставлялся с заказом по индексу в другом срезе, из-за чего второй
// перевод на один адрес ронял сервер (index out of range).
//
// Теперь источник правды — база: каждый проход берёт открытые заказы, для
// каждого проверяет его собственный адрес, сохраняет найденные выходы в
// payment_transactions и обновляет статус заказа.
func (e *EventHandler) scanOnce(ctx context.Context, m Scanner) {
	defer func() {
		// Истечение — после проверки адресов: заказ, оплату которого только
		// что нашли, уже не в статусе waiting и не истечёт.
		if ctx.Err() != nil {
			return
		}
		n, err := e.db.ExpireOrders(ctx, e.opt.Network, e.opt.OrderTTL)
		if err != nil {
			logging.WriteLog(err, "Ошибка истечения заказов")
		} else if n > 0 {
			log.Printf("Монитор: истёк срок у %d заказов", n)
		}
	}()

	orders, err := e.db.ListWaitingOrders(ctx, e.opt.Network)
	if err != nil {
		logging.WriteLog(err, "Ошибка чтения открытых заказов")
		return
	}
	if len(orders) == 0 {
		return
	}
	tip, err := m.TipHeight(ctx)
	if err != nil {
		logging.WriteLog(err, "Ошибка получения высоты блокчейна")
		return
	}
	for _, order := range orders {
		if ctx.Err() != nil {
			return
		}
		// Ошибка по одному адресу не прерывает проверку остальных.
		if err := e.checkOrder(ctx, m, order, tip); err != nil {
			logging.WriteLog(err, "Ошибка проверки заказа "+order.OrderID)
		}
	}
}

func (e *EventHandler) checkOrder(ctx context.Context, m Scanner, order database.Order, tip int64) error {
	expected, err := strconv.ParseInt(order.ExpectedAmountAtomic, 10, 64)
	if err != nil {
		return fmt.Errorf("expected amount %q: %w", order.ExpectedAmountAtomic, err)
	}
	payments, err := m.ScanAddress(ctx, order.Address, tip)
	if err != nil {
		return err
	}
	for _, p := range payments {
		if _, err := e.db.SavePayment(ctx, database.Payment{
			Network:       order.Network,
			TxID:          p.TxID,
			EventIndex:    int64(p.Vout),
			OrderID:       order.OrderID,
			Address:       p.Address,
			AmountAtomic:  strconv.FormatInt(p.AmountSatoshi, 10),
			Confirmations: p.Confirmations,
			BlockHeight:   p.BlockHeight,
			Status:        string(p.Status),
		}); err != nil {
			return fmt.Errorf("save payment %s:%d: %w", p.TxID, p.Vout, err)
		}
	}
	status := bitcoinmonitor.OrderStatus(payments, expected)
	if status == order.Status {
		return nil
	}
	if err := e.db.UpdateOrderStatus(ctx, order.OrderID, status); err != nil {
		return err
	}
	log.Printf("Монитор: заказ %s: %s → %s", order.OrderID, order.Status, status)
	return nil
}
