package servFunc

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestValidUserID(t *testing.T) {
	valid := []string{"user-1", "Иван", strings.Repeat("a", 128)}
	for _, value := range valid {
		if !validUserID(value) {
			t.Errorf("validUserID(%q) = false", value)
		}
	}
	invalid := []string{"", "user\nname", strings.Repeat("a", 129), string([]byte{0xff})}
	for _, value := range invalid {
		if validUserID(value) {
			t.Errorf("validUserID(%q) = true, want false", value)
		}
	}
}

func TestNewOrderIDIsRandomHex128Bit(t *testing.T) {
	first, err := newOrderID()
	if err != nil {
		t.Fatal(err)
	}
	second, err := newOrderID()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 || len(second) != 32 {
		t.Fatalf("unexpected ID lengths: %d, %d", len(first), len(second))
	}
	if first == second {
		t.Fatal("two generated order IDs unexpectedly matched")
	}
	for _, char := range first {
		if !strings.ContainsRune("0123456789abcdef", char) {
			t.Fatalf("order ID is not lowercase hex: %q", first)
		}
	}
}

func TestNetworkForPurchase(t *testing.T) {
	server := &userServer{
		bitcoinNetwork:  "bitcoin-mainnet",
		ethereumNetwork: "ethereum-mainnet",
		purchaseNetworks: map[string]string{
			"подписка.eth": "arbitrum-one",
		},
	}
	tests := []struct {
		name  string
		asset string
		want  string
		fail  bool
	}{
		{"Подписка.BTC", "BTC", "bitcoin-mainnet", false},
		{"Подписка.ETH", "ETH", "arbitrum-one", false},
		{"Other.ETH", "ETH", "ethereum-mainnet", false},
	}
	for _, tt := range tests {
		got, err := server.networkForPurchase(tt.name, tt.asset)
		if tt.fail && err == nil {
			t.Errorf("networkForPurchase(%q) expected error", tt.name)
			continue
		}
		if !tt.fail && (err != nil || got != tt.want) {
			t.Errorf("networkForPurchase(%q, %q) = %q, %v; want %q", tt.name, tt.asset, got, err, tt.want)
		}
	}
}

func TestNetworkForPurchaseRejectsWrongChainFamily(t *testing.T) {
	server := &userServer{
		bitcoinNetwork:   "bitcoin-mainnet",
		ethereumNetwork:  "ethereum-mainnet",
		purchaseNetworks: map[string]string{"coin.btc": "arbitrum-one"},
	}
	if _, err := server.networkForPurchase("coin.btc", "BTC"); err == nil {
		t.Fatal("BTC order must not be routed to EVM")
	}
	server.purchaseNetworks = map[string]string{"coin.eth": "bitcoin-mainnet"}
	if _, err := server.networkForPurchase("coin.eth", "ETH"); err == nil {
		t.Fatal("EVM order must not be routed to Bitcoin")
	}
}

func TestAuthInterceptor(t *testing.T) {
	const token = "a-secret-token-for-unit-testing"
	interceptor := authInterceptor(token)
	handler := func(context.Context, any) (any, error) { return "ok", nil }
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Call"}

	unauthorizedCtx := context.Background()
	if _, err := interceptor(unauthorizedCtx, nil, info, handler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing auth code = %v, want Unauthenticated", status.Code(err))
	}
	authorizedCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
	got, err := interceptor(authorizedCtx, nil, info, handler)
	if err != nil || got != "ok" {
		t.Fatalf("authorized interceptor = %v, %v", got, err)
	}
}

func TestIsLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:5003", "[::1]:5003", "localhost:5003"} {
		if !isLoopback(addr) {
			t.Errorf("isLoopback(%q) = false", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:5003", "192.0.2.1:5003", ":5003", "bad"} {
		if isLoopback(addr) {
			t.Errorf("isLoopback(%q) = true", addr)
		}
	}
}
