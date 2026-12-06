package database

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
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
