package eventsearch

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"strings"
	"time"

	"Server/cryptowallet/bitcoinmonitor"
	"Server/cryptowallet/data"
	"Server/database"
	"Server/logging"
)

type EventType string

const (
	EventNewOrder EventType = "NewOrder"
	EventNewEdit  EventType = "NewEdit"
)

const (
	NetworkBitcoin  = "bitcoin"
	NetworkEthereum = "ethereum"
)

var (
	ErrBusy          = errors.New("event queue is full")
	ErrTooManyOrders = errors.New("too many open orders")
)

type Result struct {
	Order database.Order
	Err   error
}

type Event struct {
	Type   EventType
	UserID string
	Data   any
	Reply  chan<- Result
}

// Store is the persistence interface required by the shared order handler.
type Store interface {
	CreateOrderWithAddress(ctx context.Context, o database.Order, derive func(uint32) (string, error)) (database.Order, error)
	FindOpenOrder(ctx context.Context, userID, network, asset, amountAtomic string) (*database.Order, error)
	CountOpenOrders(ctx context.Context, network string) (int64, error)
	ListWaitingOrders(ctx context.Context, network string) ([]database.Order, error)
	GetOrder(ctx context.Context, orderID string) (*database.Order, error)
	ListPaymentsByOrder(ctx context.Context, orderID string) ([]database.Payment, error)
	SavePayment(ctx context.Context, p database.Payment) (int64, error)
	SaveNetworkCheckpoint(ctx context.Context, checkpoint data.NetworkCheckpoint) error
	UpdateOrderStatus(ctx context.Context, orderID, status string) error
	ExpireOrders(ctx context.Context, network string, ttl time.Duration) (int64, error)
}

type BitcoinScanner interface {
	TipBTCHeight(ctx context.Context) (int64, error)
	ScanBtcAddress(ctx context.Context, address string, tipHeight int64) ([]bitcoinmonitor.Payment, error)
}

type EthereumScanner interface {
	ScanEthAddress(ctx context.Context, addresses []data.WatchedAddress) ([]data.Payment, error)
	Snapshot(network string) (data.NetworkCheckpoint, error)
}

type Monitors struct {
	Bitcoin  BitcoinScanner
	Ethereum EthereumScanner
}

type AddressDeriver func(index uint32) (string, error)

type NetworkOptions struct {
	Name         string
	Kind         string
	NativeSymbol string
	// TokenAddresses maps the configured ERC-20 symbol to its contract address.
	TokenAddresses map[string]string
}

type Options struct {
	Networks       []NetworkOptions
	DefaultNetwork string
	MaxOpenOrders  int64
	OrderTTL       time.Duration
	ScanInterval   time.Duration
}

type EventHandler struct {
	events   chan Event
	derivers map[string]AddressDeriver
	fallback AddressDeriver
	db       Store
	opt      Options
}

// NewEventHandler preserves the original single-network constructor.
func NewEventHandler(derive func(index uint32) (string, error)) *EventHandler {
	return &EventHandler{
		events:   make(chan Event, 100),
		fallback: derive,
		derivers: make(map[string]AddressDeriver),
	}
}

// NewMultiEventHandler maps each database network name to its own address
// deriver. Every EVM network may point to the same Ethereum deriver.
func NewMultiEventHandler(derivers map[string]AddressDeriver) *EventHandler {
	copied := make(map[string]AddressDeriver, len(derivers))
	for name, derive := range derivers {
		copied[strings.ToLower(strings.TrimSpace(name))] = derive
	}
	return &EventHandler{events: make(chan Event, 100), derivers: copied}
}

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

func (e *EventHandler) Start(ctx context.Context, db Store, monitors Monitors, opt Options) error {
	if db == nil || len(opt.Networks) == 0 || opt.MaxOpenOrders < 1 || opt.OrderTTL <= 0 || opt.ScanInterval <= 0 {
		return fmt.Errorf("eventsearch: неполная конфигурация")
	}
	seen := make(map[string]struct{}, len(opt.Networks))
	for _, network := range opt.Networks {
		name := strings.ToLower(strings.TrimSpace(network.Name))
		if name == "" {
			return fmt.Errorf("eventsearch: имя сети не задано")
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("eventsearch: сеть %q указана несколько раз", network.Name)
		}
		seen[name] = struct{}{}
		switch network.Kind {
		case NetworkBitcoin:
			if monitors.Bitcoin == nil {
				return fmt.Errorf("eventsearch: для сети %q не задан Bitcoin monitor", network.Name)
			}
		case NetworkEthereum:
			if monitors.Ethereum == nil {
				return fmt.Errorf("eventsearch: для сети %q не задан Ethereum monitor", network.Name)
			}
		default:
			return fmt.Errorf("eventsearch: неизвестный тип сети %q для %q", network.Kind, network.Name)
		}
		if e.deriver(name) == nil {
			return fmt.Errorf("eventsearch: для сети %q не задан генератор адресов", network.Name)
		}
	}
	if strings.TrimSpace(opt.DefaultNetwork) == "" {
		return fmt.Errorf("eventsearch: сеть по умолчанию не задана")
	}

	e.db, e.opt = db, opt
	go e.watch(ctx, monitors)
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
		select {
		case event.Reply <- result:
		default:
		}
	}
}

func (e *EventHandler) createOrder(ctx context.Context, order database.Order) (database.Order, error) {
	if strings.TrimSpace(order.Network) == "" {
		order.Network = e.opt.DefaultNetwork
	}
	derive := e.deriver(order.Network)
	if derive == nil {
		return database.Order{}, fmt.Errorf("для сети %q не настроена генерация адресов", order.Network)
	}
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
	return e.db.CreateOrderWithAddress(ctx, order, derive)
}

func (e *EventHandler) deriver(network string) AddressDeriver {
	if derive := e.derivers[strings.ToLower(strings.TrimSpace(network))]; derive != nil {
		return derive
	}
	return e.fallback
}

func (e *EventHandler) watch(ctx context.Context, monitors Monitors) {
	ticker := time.NewTicker(e.opt.ScanInterval)
	defer ticker.Stop()
	for {
		e.scanOnce(ctx, monitors)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (e *EventHandler) scanOnce(ctx context.Context, monitors Monitors) {
	var ethereumOrders []database.Order
	activeEthereumOrders := make(map[string]database.Order)
	var watched []data.WatchedAddress

	for _, network := range e.opt.Networks {
		if ctx.Err() != nil {
			return
		}
		orders, err := e.db.ListWaitingOrders(ctx, network.Name)
		if err != nil {
			logging.WriteLog(err, "Ошибка чтения открытых заказов сети "+network.Name)
		} else {
			switch network.Kind {
			case NetworkBitcoin:
				e.scanBitcoinNetwork(ctx, monitors.Bitcoin, network, orders)
			case NetworkEthereum:
				for _, order := range orders {
					ethereumOrders = append(ethereumOrders, order)
					activeEthereumOrders[order.OrderID] = order
					watched = append(watched, data.WatchedAddress{
						Address:  order.Address,
						OrderID:  order.OrderID,
						Networks: []string{network.Name},
					})
				}
			}
		}

		if ctx.Err() == nil {
			n, expireErr := e.db.ExpireOrders(ctx, network.Name, e.opt.OrderTTL)
			if expireErr != nil {
				logging.WriteLog(expireErr, "Ошибка истечения заказов сети "+network.Name)
			} else if n > 0 {
				log.Printf("Монитор %s: истёк срок у %d заказов", network.Name, n)
			}
		}
	}

	if monitors.Ethereum == nil || ctx.Err() != nil {
		return
	}
	// Scan is deliberately called even with an empty watch list. The EVM
	// monitor still has to advance pending confirmations and detect reorgs for
	// previously completed orders.
	payments, scanErr := monitors.Ethereum.ScanEthAddress(ctx, watched)
	if scanErr != nil {
		logging.WriteLog(scanErr, "Ошибка сканирования Ethereum/EVM сетей")
	}

	touchedOrders := make(map[string]database.Order, len(ethereumOrders)+len(payments))
	for id, order := range activeEthereumOrders {
		touchedOrders[id] = order
	}
	for _, payment := range payments {
		if ctx.Err() != nil {
			return
		}
		order, ok := touchedOrders[payment.OrderID]
		if !ok {
			stored, getErr := e.db.GetOrder(ctx, payment.OrderID)
			if getErr != nil {
				logging.WriteLog(getErr, "Ошибка чтения заказа для EVM-платежа "+payment.OrderID)
				continue
			}
			if stored == nil {
				continue
			}
			order = *stored
			touchedOrders[payment.OrderID] = order
		}
		if !strings.EqualFold(order.Network, payment.Network) {
			continue
		}
		if saveErr := e.saveEthereumPayment(ctx, order, payment); saveErr != nil {
			logging.WriteLog(saveErr, "Ошибка сохранения EVM-платежа заказа "+order.OrderID)
		}
	}

	// Recalculate every currently open EVM order and every older order touched
	// by a reorg/confirmation event. Historical completed orders are otherwise
	// not returned by ListWaitingOrders.
	for _, order := range touchedOrders {
		if ctx.Err() != nil {
			return
		}
		newStatus, statusErr := e.ethereumOrderStatus(ctx, order)
		if statusErr != nil {
			logging.WriteLog(statusErr, "Ошибка расчёта статуса EVM-заказа "+order.OrderID)
			continue
		}
		if newStatus != order.Status {
			if updateErr := e.db.UpdateOrderStatus(ctx, order.OrderID, newStatus); updateErr != nil {
				logging.WriteLog(updateErr, "Ошибка обновления статуса заказа "+order.OrderID)
			} else {
				log.Printf("Монитор: заказ %s: %s → %s", order.OrderID, order.Status, newStatus)
			}
		}
	}

	// Persist each configured EVM network's cursor and reorg journal even when
	// this pass found no customer payments.
	for _, network := range e.opt.Networks {
		if network.Kind != NetworkEthereum || ctx.Err() != nil {
			continue
		}
		checkpoint, snapshotErr := monitors.Ethereum.Snapshot(network.Name)
		if snapshotErr != nil {
			logging.WriteLog(snapshotErr, "Ошибка создания checkpoint сети "+network.Name)
			continue
		}
		if saveErr := e.db.SaveNetworkCheckpoint(ctx, checkpoint); saveErr != nil {
			logging.WriteLog(saveErr, "Ошибка сохранения checkpoint сети "+network.Name)
		}
	}
}

func (e *EventHandler) scanBitcoinNetwork(ctx context.Context, monitor BitcoinScanner, network NetworkOptions, orders []database.Order) {
	if monitor == nil || len(orders) == 0 || ctx.Err() != nil {
		return
	}
	tip, err := monitor.TipBTCHeight(ctx)
	if err != nil {
		logging.WriteLog(err, "Ошибка получения высоты Bitcoin: "+network.Name)
		return
	}
	for _, order := range orders {
		if ctx.Err() != nil {
			return
		}
		payments, scanErr := monitor.ScanBtcAddress(ctx, order.Address, tip)
		if scanErr != nil {
			logging.WriteLog(scanErr, "Ошибка проверки заказа "+order.OrderID)
			continue
		}
		for _, payment := range payments {
			if _, saveErr := e.db.SavePayment(ctx, database.Payment{
				Network:       order.Network,
				TxID:          payment.TxID,
				EventIndex:    int64(payment.Vout),
				EventKey:      fmt.Sprintf("legacy:%d", payment.Vout),
				OrderID:       order.OrderID,
				Address:       payment.Address,
				Asset:         "BTC",
				AmountAtomic:  strconv.FormatInt(payment.AmountSatoshi, 10),
				Confirmations: payment.Confirmations,
				BlockHeight:   payment.BlockHeight,
				Status:        string(payment.Status),
			}); saveErr != nil {
				logging.WriteLog(saveErr, fmt.Sprintf("Ошибка сохранения BTC-платежа %s:%d", payment.TxID, payment.Vout))
			}
		}
		expected, parseErr := strconv.ParseInt(order.ExpectedAmountAtomic, 10, 64)
		if parseErr != nil {
			logging.WriteLog(parseErr, "Некорректная ожидаемая сумма заказа "+order.OrderID)
			continue
		}
		newStatus := bitcoinmonitor.OrderStatus(payments, expected)
		if newStatus != order.Status {
			if updateErr := e.db.UpdateOrderStatus(ctx, order.OrderID, newStatus); updateErr != nil {
				logging.WriteLog(updateErr, "Ошибка обновления статуса заказа "+order.OrderID)
			} else {
				log.Printf("Монитор: заказ %s: %s → %s", order.OrderID, order.Status, newStatus)
			}
		}
	}
}

func (e *EventHandler) saveEthereumPayment(ctx context.Context, order database.Order, payment data.Payment) error {
	eventKey := strings.TrimSpace(payment.ID)
	if eventKey == "" {
		eventKey = fmt.Sprintf("evm:%d:%s:%d:%s", payment.ChainID, strings.ToLower(payment.TxID), payment.LogIndex, payment.TraceAddress)
	}
	eventIndex := int64(payment.LogIndex)
	asset := strings.TrimSpace(payment.TokenSymbol)
	if asset == "" {
		asset = e.networkOptions(order.Network).NativeSymbol
	}
	if asset == "" {
		asset = "native"
	}
	_, err := e.db.SavePayment(ctx, database.Payment{
		Network:       order.Network,
		TxID:          payment.TxID,
		EventIndex:    eventIndex,
		EventKey:      eventKey,
		OrderID:       order.OrderID,
		Address:       payment.Address,
		Asset:         asset,
		TokenAddress:  strings.ToLower(payment.TokenAddress),
		TokenSymbol:   payment.TokenSymbol,
		TokenDecimals: int16(payment.TokenDecimals),
		AmountAtomic:  payment.AmountWei,
		Confirmations: payment.Confirmations,
		BlockHeight:   payment.BlockHeight,
		Status:        string(payment.Status),
	})
	if err != nil {
		return fmt.Errorf("save EVM payment %s/%s: %w", payment.TxID, eventKey, err)
	}
	return nil
}

func (e *EventHandler) ethereumOrderStatus(ctx context.Context, order database.Order) (string, error) {
	network := e.networkOptions(order.Network)
	tokenAddress, err := resolveTokenAddress(order.Asset, network)
	if err != nil {
		return "", err
	}
	expected, ok := new(big.Int).SetString(strings.TrimSpace(order.ExpectedAmountAtomic), 10)
	if !ok || expected.Sign() <= 0 {
		return "", fmt.Errorf("некорректная ожидаемая сумма %q", order.ExpectedAmountAtomic)
	}
	payments, err := e.db.ListPaymentsByOrder(ctx, order.OrderID)
	if err != nil {
		return "", fmt.Errorf("read payments: %w", err)
	}

	received := new(big.Int)
	hasConfirming := false
	for _, payment := range payments {
		if !strings.EqualFold(payment.Network, order.Network) ||
			!strings.EqualFold(strings.TrimSpace(payment.TokenAddress), tokenAddress) {
			continue
		}
		switch payment.Status {
		case string(data.StatusReady):
			amount, valid := new(big.Int).SetString(strings.TrimSpace(payment.AmountAtomic), 10)
			if valid && amount.Sign() > 0 {
				received.Add(received, amount)
			}
		case string(data.StatusConfirming), string(data.StatusMempool):
			hasConfirming = true
		}
	}

	if received.Cmp(expected) >= 0 {
		return "completed", nil
	}
	if hasConfirming {
		return "confirming", nil
	}
	if received.Sign() > 0 {
		return "underpaid", nil
	}
	return "waiting", nil
}

func resolveTokenAddress(asset string, network NetworkOptions) (string, error) {
	asset = strings.TrimSpace(asset)
	if asset == "" || strings.EqualFold(asset, "native") || strings.EqualFold(asset, network.NativeSymbol) {
		return "", nil
	}
	if strings.HasPrefix(strings.ToLower(asset), "0x") {
		if len(asset) != 42 {
			return "", fmt.Errorf("некорректный адрес токена %q", asset)
		}
		return strings.ToLower(asset), nil
	}
	for symbol, address := range network.TokenAddresses {
		if strings.EqualFold(symbol, asset) {
			return strings.ToLower(strings.TrimSpace(address)), nil
		}
	}
	return "", fmt.Errorf("актив %q не является нативной монетой сети %q и не найден среди её ERC-20 токенов", asset, network.Name)
}

func (e *EventHandler) networkOptions(name string) NetworkOptions {
	for _, network := range e.opt.Networks {
		if strings.EqualFold(strings.TrimSpace(network.Name), strings.TrimSpace(name)) {
			return network
		}
	}
	return NetworkOptions{}
}
