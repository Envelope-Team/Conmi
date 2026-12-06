package eventsearch

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"Server/cryptowallet/bitcoinmonitor"
	"Server/database"
)

// Полная очередь не блокирует вызывающего: сразу возвращается ErrBusy.
func TestPublishDoesNotBlockWhenFull(t *testing.T) {
	h := NewEventHandler(nil) // обработчик не запущен, очередь не разбирается
	for i := 0; i < cap(h.events); i++ {
		if err := h.Publish(context.Background(), Event{Type: EventNewOrder}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Publish(context.Background(), Event{Type: EventNewOrder}); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
}

// fakeStore — хранилище в памяти. Используется только из одной горутины.
type fakeStore struct {
	orders   map[string]*database.Order
	payments map[string]database.Payment
	next     uint32
	expired  int
}

func newFakeStore() *fakeStore {
	return &fakeStore{orders: map[string]*database.Order{}, payments: map[string]database.Payment{}, next: 2}
}

func open(status string) bool {
	return status == "waiting" || status == "detected" || status == "confirming" || status == "underpaid"
}

func (f *fakeStore) CreateOrderWithAddress(_ context.Context, o database.Order, derive func(uint32) (string, error)) (database.Order, error) {
	a, err := derive(f.next)
	if err != nil {
		return database.Order{}, err
	}
	o.Address, o.DerivationIndex, o.Status = a, int64(f.next), "waiting"
	f.next++
	f.orders[o.OrderID] = &o
	return o, nil
}

func (f *fakeStore) FindOpenOrder(_ context.Context, user, network, asset, amount string) (*database.Order, error) {
	for _, o := range f.orders {
		if o.UserID == user && o.Network == network && o.Asset == asset && o.ExpectedAmountAtomic == amount && open(o.Status) {
			c := *o
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeStore) CountOpenOrders(_ context.Context, network string) (int64, error) {
	var n int64
	for _, o := range f.orders {
		if o.Network == network && open(o.Status) {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) ListWaitingOrders(_ context.Context, network string) ([]database.Order, error) {
	var out []database.Order
	for _, o := range f.orders {
		if o.Network == network && open(o.Status) {
			out = append(out, *o)
		}
	}
	return out, nil
}

func (f *fakeStore) SavePayment(_ context.Context, p database.Payment) (int64, error) {
	f.payments[fmt.Sprintf("%s:%d", p.TxID, p.EventIndex)] = p
	return int64(len(f.payments)), nil
}

func (f *fakeStore) UpdateOrderStatus(_ context.Context, id, status string) error {
	f.orders[id].Status = status
	return nil
}

func (f *fakeStore) ExpireOrders(context.Context, string, time.Duration) (int64, error) {
	f.expired++
	return 0, nil
}

type fakeScanner map[string][]bitcoinmonitor.Payment

func (fakeScanner) TipHeight(context.Context) (int64, error) { return 100, nil }

func (s fakeScanner) ScanAddress(_ context.Context, addr string, _ int64) ([]bitcoinmonitor.Payment, error) {
	if addr == "broken" {
		return nil, errors.New("api down")
	}
	return s[addr], nil
}

func newTestHandler(db *fakeStore, max int64) *EventHandler {
	h := NewEventHandler(func(i uint32) (string, error) { return fmt.Sprintf("addr-%d", i), nil })
	h.db = db
	h.opt = Options{Network: "bitcoin-testnet", MaxOpenOrders: max, OrderTTL: time.Hour, ScanInterval: time.Minute}
	return h
}

func order(id, user string) database.Order {
	return database.Order{OrderID: id, UserID: user, Network: "bitcoin-testnet", Asset: "BTC", ExpectedAmountAtomic: "2000"}
}

func TestCreateOrderReusesOpenOrderAndLimits(t *testing.T) {
	db := newFakeStore()
	h := newTestHandler(db, 2)
	ctx := context.Background()

	a, err := h.createOrder(ctx, order("o1", "alice"))
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.createOrder(ctx, order("o2", "alice"))
	if err != nil || again.OrderID != "o1" || again.Address != a.Address {
		t.Fatalf("repeat request must reuse open order: %+v %v", again, err)
	}
	if _, err := h.createOrder(ctx, order("o3", "bob")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.createOrder(ctx, order("o4", "carol")); !errors.Is(err, ErrTooManyOrders) {
		t.Fatalf("limit: %v", err)
	}
}

// Каждый платёж относится к заказу по его собственному адресу; несколько
// выходов на один адрес и сбой API по одному адресу ничего не ломают.
func TestScanOnceUpdatesStatuses(t *testing.T) {
	db := newFakeStore()
	h := newTestHandler(db, 10)
	ctx := context.Background()
	for _, id := range []string{"paid", "partial", "idle"} {
		if _, err := h.createOrder(ctx, order(id, id)); err != nil {
			t.Fatal(err)
		}
	}
	db.orders["broken"] = &database.Order{OrderID: "broken", Network: "bitcoin-testnet", Address: "broken",
		ExpectedAmountAtomic: "2000", Status: "waiting"}

	ready := func(tx string, v int64) bitcoinmonitor.Payment {
		return bitcoinmonitor.Payment{TxID: tx, Address: "", AmountSatoshi: v, Confirmed: true, Status: bitcoinmonitor.StatusReady}
	}
	sc := fakeScanner{
		db.orders["paid"].Address:    {ready("t1", 1500), ready("t2", 600)},
		db.orders["partial"].Address: {ready("t3", 100)},
	}
	h.scanOnce(ctx, sc)

	want := map[string]string{"paid": "completed", "partial": "underpaid", "idle": "waiting", "broken": "waiting"}
	for id, st := range want {
		if db.orders[id].Status != st {
			t.Errorf("%s: status %s, want %s", id, db.orders[id].Status, st)
		}
	}
	if len(db.payments) != 3 {
		t.Errorf("saved %d payments, want 3", len(db.payments))
	}
	if db.expired != 1 {
		t.Errorf("expire must run once per scan, ran %d", db.expired)
	}
}

func TestStartValidatesOptions(t *testing.T) {
	h := NewEventHandler(nil)
	if err := h.Start(context.Background(), newFakeStore(), fakeScanner{}, Options{}); err == nil {
		t.Fatal("empty options must be rejected")
	}
}
