package ethereummonitor

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testMonitorConfig(url string) Config {
	return Config{
		RequiredConfirmations: 3,
		Networks: []NetworkConfig{{
			Name: "ethereum-mainnet", ChainID: 1, RPCURL: url,
			StartBlock: 100, StartBlockSet: true,
		}},
	}
}

func TestWithDefaults(t *testing.T) {
	got := WithDefaults(Config{Networks: []NetworkConfig{{Name: "local", ChainID: 31337}}})
	if got.RequiredConfirmations != 12 || got.MaxBlocksPerScan != 100 || got.MaxAddressesPerLogQuery != 100 || got.ReorgWindow != 64 {
		t.Fatalf("unexpected monitor defaults: %#v", got)
	}
	if got.Networks[0].NativeSymbol != "ETH" || got.Networks[0].NativeDecimals != 18 || got.Networks[0].RequiredConfirmations != 12 {
		t.Fatalf("unexpected network defaults: %#v", got.Networks[0])
	}
}

func TestNewRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{"no networks", Config{}},
		{"no name", Config{Networks: []NetworkConfig{{ChainID: 1, RPCURL: "https://rpc.example"}}}},
		{"zero chain id", Config{Networks: []NetworkConfig{{Name: "eth", RPCURL: "https://rpc.example"}}}},
		{"no rpc", Config{Networks: []NetworkConfig{{Name: "eth", ChainID: 1}}}},
		{"remote http", Config{Networks: []NetworkConfig{{Name: "eth", ChainID: 1, RPCURL: "http://rpc.example"}}}},
		{"duplicate network", Config{Networks: []NetworkConfig{
			{Name: "eth", ChainID: 1, RPCURL: "https://one.example"},
			{Name: "ETH", ChainID: 1, RPCURL: "https://two.example"},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.cfg); err == nil {
				t.Fatal("New should reject invalid config")
			}
		})
	}
}

func TestNewAcceptsLocalHTTPRPC(t *testing.T) {
	m, err := New(testMonitorConfig("http://127.0.0.1:8545"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if m == nil {
		t.Fatal("New returned nil monitor")
	}
}

func TestSetNextBlockSnapshotRestore(t *testing.T) {
	m, err := New(testMonitorConfig("http://localhost:8545"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetNextBlock("ETHEREUM-MAINNET", 123); err != nil {
		t.Fatalf("SetNextBlock: %v", err)
	}
	checkpoint, err := m.Snapshot("ethereum-mainnet")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if checkpoint.NextBlock != 123 || !checkpoint.CursorInitialized || checkpoint.ChainID != 1 {
		t.Fatalf("unexpected snapshot: %#v", checkpoint)
	}

	restored, err := New(testMonitorConfig("http://localhost:8545"))
	if err != nil {
		t.Fatal(err)
	}
	if err := restored.RestoreCheckpoint(checkpoint); err != nil {
		t.Fatalf("RestoreCheckpoint: %v", err)
	}
	got, err := restored.NextBlock("ethereum-mainnet")
	if err != nil || got != 123 {
		t.Fatalf("NextBlock = %d, err=%v; want 123", got, err)
	}
}

func TestRestoreCheckpointRejectsWrongChainID(t *testing.T) {
	m, err := New(testMonitorConfig("http://localhost:8545"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.RestoreCheckpoint(NetworkCheckpoint{Network: "ethereum-mainnet", ChainID: 42161}); err == nil {
		t.Fatal("checkpoint with another chain ID should fail")
	}
}

func TestNormalizeAddressAndTopicRoundTrip(t *testing.T) {
	address := "0x52908400098527886E0F7030069857D2E4169EE7"
	normalized, err := normalizeAddress("  " + address + "  ")
	if err != nil {
		t.Fatal(err)
	}
	if normalized != strings.ToLower(address) {
		t.Fatalf("normalizeAddress = %q", normalized)
	}
	topic := addressTopic(address)
	got, err := topicToAddress(topic)
	if err != nil {
		t.Fatalf("topicToAddress: %v", err)
	}
	if got != strings.ToLower(address) {
		t.Fatalf("topic roundtrip = %s, want %s", got, strings.ToLower(address))
	}
	if _, err := normalizeAddress("0x1234"); err == nil {
		t.Fatal("short address should fail")
	}
}

func TestParseHexQuantities(t *testing.T) {
	if got, err := parseHexUint64("0x2a"); err != nil || got != 42 {
		t.Fatalf("parseHexUint64 = %d, %v; want 42", got, err)
	}
	if _, err := parseHexUint64("0x10000000000000000"); err == nil {
		t.Fatal("uint64 overflow should fail")
	}
	if got, err := parseHexBigInt("0xff"); err != nil || got.String() != "255" {
		t.Fatalf("parseHexBigInt = %v, %v; want 255", got, err)
	}
	if _, err := parseHexBigInt("0xzz"); err == nil {
		t.Fatal("invalid hex should fail")
	}
}

func TestFormatUnits(t *testing.T) {
	tests := []struct {
		amount string
		dec    uint8
		want   string
	}{
		{"1000000000000000000", 18, "1"},
		{"1234500", 6, "1.2345"},
		{"1", 18, "0.000000000000000001"},
		{"123", 0, "123"},
		{"0", 18, "0"},
	}
	for _, tt := range tests {
		got, err := FormatUnits(tt.amount, tt.dec)
		if err != nil || got != tt.want {
			t.Errorf("FormatUnits(%q, %d) = %q, %v; want %q", tt.amount, tt.dec, got, err, tt.want)
		}
	}
	if _, err := FormatUnits("-1", 18); err == nil {
		t.Fatal("negative amount should fail")
	}
}

func TestPaymentProcessorManyAggregatesAndDeduplicates(t *testing.T) {
	address := "0x1111111111111111111111111111111111111111"
	payments := []Payment{
		{ID: "p1", OrderID: "o1", Address: address, Network: "base-mainnet", ChainID: 8453, AmountWei: "600", Confirmed: true, Status: StatusReady},
		{ID: "p1", OrderID: "o1", Address: address, Network: "base-mainnet", ChainID: 8453, AmountWei: "600", Confirmed: true, Status: StatusReady}, // duplicate update
		{ID: "p2", OrderID: "o1", Address: address, Network: "base-mainnet", ChainID: 8453, AmountWei: "500", Confirmed: true, Status: StatusReady},
		{ID: "p3", OrderID: "other", Address: address, Network: "base-mainnet", ChainID: 8453, AmountWei: "9999", Confirmed: true, Status: StatusReady},
		{ID: "p4", OrderID: "o1", Address: address, Network: "base-mainnet", ChainID: 8453, AmountWei: "9999", Confirmed: false, Status: StatusConfirming},
	}
	check := &Check{Sum: "1000", Addr: address, Network: "base-mainnet", ChainID: 8453, OrderID: "o1"}
	got := PaymentProcessorMany(payments, check)
	if got != check || !check.PayConfirm || !check.Overpaid || check.ReceivedSum != "1100" {
		t.Fatalf("unexpected aggregated check: %#v", check)
	}
}

func TestPaymentProcessorRequiresExactToken(t *testing.T) {
	address := "0x1111111111111111111111111111111111111111"
	p := &Payment{ID: "p1", OrderID: "o1", Address: address, Network: "ethereum-mainnet", ChainID: 1, AmountWei: "100", Confirmed: true, Status: StatusReady, TokenAddress: "0x2222222222222222222222222222222222222222"}
	check := &Check{Sum: "100", Addr: address, Network: "ethereum-mainnet", ChainID: 1, OrderID: "o1", TokenAddress: "0x3333333333333333333333333333333333333333"}
	PaymentProcessor(p, check)
	if check.PayConfirm || check.ReceivedSum != "0" {
		t.Fatalf("payment with different token was accepted: %#v", check)
	}
}

func TestWatchedForNetworkHonorsNetworkSelection(t *testing.T) {
	m, err := New(Config{
		Networks: []NetworkConfig{
			{Name: "ethereum-mainnet", ChainID: 1, RPCURL: "http://localhost:8545"},
			{Name: "arbitrum-one", ChainID: 42161, RPCURL: "http://localhost:8546"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	address := "0x1111111111111111111111111111111111111111"
	allNetworks, err := watchedForNetwork([]WatchedAddress{{Address: address, OrderID: "all"}}, m.networks[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(allNetworks) != 1 {
		t.Fatalf("empty Networks should watch on every chain; got %#v", allNetworks)
	}
	filtered, err := watchedForNetwork([]WatchedAddress{{Address: address, OrderID: "arb", Networks: []string{"arbitrum-one"}}}, m.networks[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 0 {
		t.Fatalf("address restricted to Arbitrum appeared on Ethereum: %#v", filtered)
	}
	filtered, err = watchedForNetwork([]WatchedAddress{{Address: address, OrderID: "arb", Networks: []string{"ARBITRUM-ONE"}}}, m.networks[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 {
		t.Fatalf("case-insensitive network selection failed: %#v", filtered)
	}
}

func TestWatchedForNetworkRejectsConflictingDuplicateRegistration(t *testing.T) {
	m, err := New(testMonitorConfig("http://localhost:8545"))
	if err != nil {
		t.Fatal(err)
	}
	address := "0x1111111111111111111111111111111111111111"
	_, err = watchedForNetwork([]WatchedAddress{
		{Address: address, OrderID: "same-order", StartBlock: 10},
		{Address: address, OrderID: "same-order", StartBlock: 20},
	}, m.networks[0])
	if err == nil {
		t.Fatal("conflicting duplicate registrations should fail")
	}
}

func TestGetChainIDAndTipHeightWithMockRPC(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var request rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		result := "0x1"
		if request.Method == "eth_blockNumber" {
			result = "0x64"
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%q}`, request.ID, result)
	}))
	defer server.Close()

	cfg := Config{
		HTTPClient:            server.Client(),
		RequiredConfirmations: 2,
		Networks:              []NetworkConfig{{Name: "ethereum-mainnet", ChainID: 1, RPCURL: server.URL}},
	}
	m, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	chainID, err := m.GetChainID(context.Background(), "ethereum-mainnet")
	if err != nil || chainID != 1 {
		t.Fatalf("GetChainID = %d, %v", chainID, err)
	}
	tip, err := m.GetTipHeight(context.Background(), "ethereum-mainnet")
	if err != nil || tip != 100 {
		t.Fatalf("GetTipHeight = %d, %v", tip, err)
	}
}

func TestConfirmationCountSaturates(t *testing.T) {
	got := confirmationCount(math.MaxUint64, 0)
	if got != math.MaxInt64 {
		t.Fatalf("confirmationCount overflow = %d, want %d", got, int64(math.MaxInt64))
	}
	if got := statusFor(10, 9, 2); got != StatusReady {
		t.Fatalf("statusFor = %s, want ready", got)
	}
	if got := statusFor(10, 10, 2); got != StatusConfirming {
		t.Fatalf("statusFor = %s, want confirming", got)
	}
}

func TestIsRPCUnavailable(t *testing.T) {
	if !IsRPCUnavailable(fmt.Errorf("HTTP 503 service unavailable")) {
		t.Fatal("HTTP 503 should be temporary")
	}
	if IsRPCUnavailable(fmt.Errorf("invalid address")) {
		t.Fatal("invalid address should not be temporary")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	if !IsRPCUnavailable(ctx.Err()) {
		t.Fatal("deadline exceeded should be temporary")
	}
}
