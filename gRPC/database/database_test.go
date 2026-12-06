package database

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// Интеграционный тест с настоящим PostgreSQL. Пропускается, если не задан
// TEST_DATABASE_URL (например, postgres://postgres:pass@127.0.0.1:5432/postgres).
func TestUniqueOrderAddresses(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	db, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Повторная миграция не должна падать.
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	derive := func(i uint32) (string, error) { return fmt.Sprintf("addr-%d", i), nil }

	// 30 параллельных заказов: у всех разные индексы и адреса, индекс 1 не выдаётся.
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := map[int64]bool{}
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			o, err := db.CreateOrderWithAddress(ctx, Order{
				OrderID: fmt.Sprintf("order-%d-%d", os.Getpid(), i), UserID: "u", Network: "bitcoin-mainnet",
				Asset: "BTC", ExpectedAmountAtomic: "100000",
			}, derive)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if o.DerivationIndex < 2 || seen[o.DerivationIndex] || o.CreatedAt.IsZero() {
				t.Errorf("bad order %+v", o)
			}
			seen[o.DerivationIndex] = true
		}(i)
	}
	wg.Wait()

	// Повторное использование адреса запрещено на уровне базы.
	dup := Order{OrderID: fmt.Sprintf("dup-%d", os.Getpid()), UserID: "u", Network: "bitcoin-mainnet", Asset: "BTC",
		Address: "addr-2", ExpectedAmountAtomic: "1"}
	if err := db.CreateOrder(ctx, &dup); err == nil {
		t.Fatal("duplicate address must be rejected")
	}
}

// Открытые заказы, повторное использование, сохранение платежей и истечение срока.
func TestOpenOrdersLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	db, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	net := fmt.Sprintf("test-net-%d", os.Getpid())
	user := fmt.Sprintf("user-%d", os.Getpid())
	derive := func(i uint32) (string, error) { return fmt.Sprintf("%s-addr-%d", net, i), nil }
	o, err := db.CreateOrderWithAddress(ctx, Order{OrderID: net + "-o1", UserID: user, Network: net,
		Asset: "BTC", ExpectedAmountAtomic: "2000"}, derive)
	if err != nil {
		t.Fatal(err)
	}

	found, err := db.FindOpenOrder(ctx, user, net, "BTC", "2000")
	if err != nil || found == nil || found.OrderID != o.OrderID || found.DerivationIndex != o.DerivationIndex {
		t.Fatalf("FindOpenOrder: %+v %v", found, err)
	}
	if other, err := db.FindOpenOrder(ctx, user, net, "BTC", "3000"); err != nil || other != nil {
		t.Fatalf("other amount must not match: %+v %v", other, err)
	}
	if n, err := db.CountOpenOrders(ctx, net); err != nil || n != 1 {
		t.Fatalf("CountOpenOrders: %d %v", n, err)
	}

	p := Payment{Network: net, TxID: "tx1", EventIndex: 0, OrderID: o.OrderID, Address: o.Address,
		AmountAtomic: "1000", Status: "mempool"}
	if _, err := db.SavePayment(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Confirmations, p.BlockHeight, p.Status = 3, 100, "ready"
	if _, err := db.SavePayment(ctx, p); err != nil {
		t.Fatalf("repeat SavePayment must update: %v", err)
	}
	if ps, _ := db.ListPaymentsByOrder(ctx, o.OrderID); len(ps) != 1 || ps[0].Status != "ready" {
		t.Fatalf("payments: %+v", ps)
	}

	if err := db.UpdateOrderStatus(ctx, o.OrderID, "underpaid"); err != nil {
		t.Fatal(err)
	}
	if list, err := db.ListWaitingOrders(ctx, net); err != nil || len(list) != 1 {
		t.Fatalf("underpaid order must stay watched: %+v %v", list, err)
	}
	if n, err := db.ExpireOrders(ctx, net, time.Hour); err != nil || n != 0 {
		t.Fatalf("fresh order must not expire: %d %v", n, err)
	}
	if _, err := db.pool.Exec(ctx, `UPDATE payment_orders SET created_at = NOW() - INTERVAL '2 hours' WHERE order_id = $1`, o.OrderID); err != nil {
		t.Fatal(err)
	}
	if n, err := db.ExpireOrders(ctx, net, time.Hour); err != nil || n != 1 {
		t.Fatalf("old order must expire: %d %v", n, err)
	}
	if list, _ := db.ListWaitingOrders(ctx, net); len(list) != 0 {
		t.Fatalf("expired order must not be watched: %+v", list)
	}
}
