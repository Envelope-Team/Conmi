package eventsearch

import (
	"context"
	"errors"
	"testing"
	"time"

	"Server/cryptowallet/data"
	"Server/database"
)

type fakeStore struct {
	openCount   int64
	existing    *database.Order
	created     database.Order
	payments    []database.Payment
	saved       database.Payment
	updatedID   string
	updatedTo   string
	checkpoint  data.NetworkCheckpoint
	deriveIndex uint32
}

func (f *fakeStore) CreateOrderWithAddress(_ context.Context, order database.Order, derive func(uint32) (string, error)) (database.Order, error) {
	f.deriveIndex++
	address, err := derive(f.deriveIndex)
	if err != nil {
		return database.Order{}, err
	}
	order.Address = address
	order.DerivationIndex = int64(f.deriveIndex)
	order.Status = "waiting"
	f.created = order
	return order, nil
}
func (f *fakeStore) FindOpenOrder(context.Context, string, string, string, string) (*database.Order, error) {
	return f.existing, nil
}
func (f *fakeStore) CountOpenOrders(context.Context, string) (int64, error) { return f.openCount, nil }
func (f *fakeStore) ListWaitingOrders(context.Context, string) ([]database.Order, error) {
	return nil, nil
}
func (f *fakeStore) GetOrder(context.Context, string) (*database.Order, error) { return nil, nil }
func (f *fakeStore) ListPaymentsByOrder(context.Context, string) ([]database.Payment, error) {
	return append([]database.Payment(nil), f.payments...), nil
}
func (f *fakeStore) SavePayment(_ context.Context, p database.Payment) (int64, error) {
	f.saved = p
	return 1, nil
}
func (f *fakeStore) SaveNetworkCheckpoint(_ context.Context, p data.NetworkCheckpoint) error {
	f.checkpoint = p
	return nil
}
func (f *fakeStore) UpdateOrderStatus(_ context.Context, id, status string) error {
	f.updatedID, f.updatedTo = id, status
	return nil
}
func (f *fakeStore) ExpireOrders(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}

func TestCreateOrderUsesNetworkSpecificDeriver(t *testing.T) {
	store := &fakeStore{}
	handler := NewMultiEventHandler(map[string]AddressDeriver{
		"bitcoin-mainnet": func(index uint32) (string, error) { return "btc-address-" + string(rune('0'+index)), nil },
		"arbitrum-one":    func(index uint32) (string, error) { return "eth-address-" + string(rune('0'+index)), nil },
	})
	handler.db = store
	handler.opt = Options{DefaultNetwork: "bitcoin-mainnet", MaxOpenOrders: 10}

	order := database.Order{OrderID: "o-eth", UserID: "u1", Network: "arbitrum-one", Asset: "ETH", ExpectedAmountAtomic: "100"}
	created, err := handler.createOrder(context.Background(), order)
	if err != nil {
		t.Fatalf("createOrder: %v", err)
	}
	if created.Address != "eth-address-1" {
		t.Fatalf("wrong deriver chosen: %q", created.Address)
	}
	if store.created.Network != "arbitrum-one" {
		t.Fatalf("network changed: %q", store.created.Network)
	}
}

func TestCreateOrderUsesDefaultNetworkWhenMissing(t *testing.T) {
	store := &fakeStore{}
	handler := NewMultiEventHandler(map[string]AddressDeriver{
		"bitcoin-mainnet": func(uint32) (string, error) { return "btc-address", nil },
	})
	handler.db = store
	handler.opt = Options{DefaultNetwork: "bitcoin-mainnet", MaxOpenOrders: 10}
	created, err := handler.createOrder(context.Background(), database.Order{OrderID: "o1", UserID: "u1", Asset: "BTC", ExpectedAmountAtomic: "10"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Network != "bitcoin-mainnet" || created.Address != "btc-address" {
		t.Fatalf("unexpected created order: %#v", created)
	}
}

func TestCreateOrderRejectsUnknownNetworkAndLimit(t *testing.T) {
	store := &fakeStore{}
	handler := NewMultiEventHandler(map[string]AddressDeriver{"bitcoin-mainnet": func(uint32) (string, error) { return "btc", nil }})
	handler.db = store
	handler.opt = Options{DefaultNetwork: "bitcoin-mainnet", MaxOpenOrders: 1}
	if _, err := handler.createOrder(context.Background(), database.Order{Network: "unknown", UserID: "u", Asset: "BTC", ExpectedAmountAtomic: "1"}); err == nil {
		t.Fatal("unknown network should fail")
	}
	store.openCount = 1
	if _, err := handler.createOrder(context.Background(), database.Order{Network: "bitcoin-mainnet", UserID: "u", Asset: "BTC", ExpectedAmountAtomic: "1"}); !errors.Is(err, ErrTooManyOrders) {
		t.Fatalf("expected ErrTooManyOrders, got %v", err)
	}
}

func TestResolveTokenAddress(t *testing.T) {
	network := NetworkOptions{Name: "ethereum-mainnet", NativeSymbol: "ETH", TokenAddresses: map[string]string{"usdc": "0x2222222222222222222222222222222222222222"}}
	for _, asset := range []string{"", "native", "ETH"} {
		got, err := resolveTokenAddress(asset, network)
		if err != nil || got != "" {
			t.Errorf("resolveTokenAddress(%q) = %q, %v; want native", asset, got, err)
		}
	}
	got, err := resolveTokenAddress("USDC", network)
	if err != nil || got != "0x2222222222222222222222222222222222222222" {
		t.Fatalf("USDC lookup = %q, %v", got, err)
	}
	if _, err := resolveTokenAddress("UNKNOWN", network); err == nil {
		t.Fatal("unknown token symbol should fail")
	}
}

func TestEthereumOrderStatusAggregatesMatchingAssetOnly(t *testing.T) {
	store := &fakeStore{payments: []database.Payment{
		{Network: "base-mainnet", TokenAddress: "", AmountAtomic: "600", Status: string(data.StatusReady)},
		{Network: "base-mainnet", TokenAddress: "", AmountAtomic: "500", Status: string(data.StatusReady)},
		{Network: "base-mainnet", TokenAddress: "0x2222222222222222222222222222222222222222", AmountAtomic: "99999", Status: string(data.StatusReady)},
	}}
	handler := NewMultiEventHandler(nil)
	handler.db = store
	handler.opt.Networks = []NetworkOptions{{Name: "base-mainnet", Kind: NetworkEthereum, NativeSymbol: "ETH"}}
	status, err := handler.ethereumOrderStatus(context.Background(), database.Order{OrderID: "o1", Network: "base-mainnet", Asset: "ETH", ExpectedAmountAtomic: "1000"})
	if err != nil {
		t.Fatal(err)
	}
	if status != "completed" {
		t.Fatalf("status = %q, want completed", status)
	}
}

func TestSaveEthereumPaymentPreservesTokenMetadata(t *testing.T) {
	store := &fakeStore{}
	handler := NewMultiEventHandler(nil)
	handler.db = store
	handler.opt.Networks = []NetworkOptions{{Name: "polygon-mainnet", Kind: NetworkEthereum, NativeSymbol: "MATIC"}}
	order := database.Order{OrderID: "o1", Network: "polygon-mainnet"}
	payment := data.Payment{
		ID: "137:0xtx:9", TxID: "0xtx", LogIndex: 9, Address: "0x1111111111111111111111111111111111111111",
		AmountWei: "1230000", TokenAddress: "0x2222222222222222222222222222222222222222",
		TokenSymbol: "USDC", TokenDecimals: 6, Confirmations: 10, BlockHeight: 100, Status: data.StatusReady,
	}
	if err := handler.saveEthereumPayment(context.Background(), order, payment); err != nil {
		t.Fatal(err)
	}
	if store.saved.EventKey != payment.ID || store.saved.Asset != "USDC" || store.saved.TokenAddress != payment.TokenAddress || store.saved.AmountAtomic != payment.AmountWei {
		t.Fatalf("saved payment lost EVM metadata: %#v", store.saved)
	}
}
