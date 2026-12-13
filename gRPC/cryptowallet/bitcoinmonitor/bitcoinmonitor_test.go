package bitcoinmonitor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestMonitor(t *testing.T, serverURL string, confirmations int64) *Monitor {
	t.Helper()
	monitor, err := New(Config{
		BaseURL:               serverURL,
		RequiredConfirmations: confirmations,
		HTTPClient:            &http.Client{Timeout: 2 * time.Second},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return monitor
}

func txJSON(id, address string, value int64, confirmed bool, height int64, vinAddress string) map[string]any {
	vin := []any{map[string]any{"prevout": map[string]any{"scriptpubkey_address": vinAddress}}}
	if vinAddress == "" {
		vin = []any{map[string]any{"prevout": nil}}
	}
	return map[string]any{
		"txid": id,
		"vin":  vin,
		"vout": []any{
			map[string]any{"scriptpubkey_address": address, "value": value},
		},
		"status": map[string]any{"confirmed": confirmed, "block_height": height},
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func TestNewValidatesConfiguration(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{name: "empty URL", cfg: Config{RequiredConfirmations: 1}},
		{name: "plain HTTP public host", cfg: Config{BaseURL: "http://example.com", RequiredConfirmations: 1}},
		{name: "unsupported scheme", cfg: Config{BaseURL: "ftp://example.com/api", RequiredConfirmations: 1}},
		{name: "missing host", cfg: Config{BaseURL: "https:///api", RequiredConfirmations: 1}},
		{name: "zero confirmations", cfg: Config{BaseURL: "https://example.com/api", RequiredConfirmations: 0}},
		{name: "negative confirmations", cfg: Config{BaseURL: "https://example.com/api", RequiredConfirmations: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.cfg); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}

	for _, raw := range []string{"http://127.0.0.1:8080/api", "http://localhost:8080/api", "http://[::1]:8080/api", "https://example.com/api"} {
		t.Run("allowed "+raw, func(t *testing.T) {
			if _, err := New(Config{BaseURL: raw, RequiredConfirmations: 1}); err != nil {
				t.Fatalf("New(%q) error = %v", raw, err)
			}
		})
	}
}

func TestTipHeight(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/blocks/tip/height" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("840001\n"))
		}))
		defer server.Close()

		m := newTestMonitor(t, server.URL+"/api/", 2)
		height, err := m.TipHeight(context.Background())
		if err != nil {
			t.Fatalf("TipHeight() error = %v", err)
		}
		if height != 840001 {
			t.Fatalf("TipHeight() = %d, want 840001", height)
		}
	})

	t.Run("zero height rejected", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("0"))
		}))
		defer server.Close()
		m := newTestMonitor(t, server.URL, 1)
		if _, err := m.TipHeight(context.Background()); err == nil {
			t.Fatal("TipHeight() error = nil, want error")
		}
	})

	t.Run("invalid body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not-a-height"))
		}))
		defer server.Close()
		m := newTestMonitor(t, server.URL, 1)
		if _, err := m.TipHeight(context.Background()); err == nil {
			t.Fatal("TipHeight() error = nil, want decode error")
		}
	})

	t.Run("HTTP error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "provider unavailable", http.StatusBadGateway)
		}))
		defer server.Close()
		m := newTestMonitor(t, server.URL, 1)
		if _, err := m.TipHeight(context.Background()); err == nil || !strings.Contains(err.Error(), "502") {
			t.Fatalf("TipHeight() error = %v, want HTTP 502 error", err)
		}
	})
}

func TestScanBTCAddressFiltersOutgoingAndCalculatesConfirmations(t *testing.T) {
	const address = "bc1qtestaddress"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/address/"+address+"/txs" {
			http.NotFound(w, r)
			return
		}
		transactions := []any{
			txJSON("confirmed-in", address, 1200, true, 100, "external-address"),
			txJSON("mempool-in", address, 500, false, 0, "external-address"),
			txJSON("outgoing", address, 9000, true, 100, address),
			txJSON("zero-output", address, 0, true, 100, "external-address"),
			txJSON("negative-output", address, -1, true, 100, "external-address"),
		}
		writeJSON(t, w, transactions)
	}))
	defer server.Close()

	m := newTestMonitor(t, server.URL, 2)
	payments, err := m.ScanBTCAddress(context.Background(), WatchedAddress{Address: address}, 101)
	if err != nil {
		t.Fatalf("ScanBTCAddress() error = %v", err)
	}
	if len(payments) != 2 {
		t.Fatalf("got %d payments, want 2: %#v", len(payments), payments)
	}
	if payments[0].TxID != "confirmed-in" || payments[0].Confirmations != 2 || payments[0].Status != StatusReady {
		t.Errorf("confirmed payment = %#v, want 2 confirmations and ready", payments[0])
	}
	if payments[1].TxID != "mempool-in" || payments[1].Confirmations != 0 || payments[1].Status != StatusMempool {
		t.Errorf("mempool payment = %#v, want mempool status", payments[1])
	}
}

func TestScanBTCAddressConfirmingAndTipBehindBlock(t *testing.T) {
	const address = "tb1qtestaddress"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, []any{txJSON("tx", address, 1000, true, 100, "external")})
	}))
	defer server.Close()
	m := newTestMonitor(t, server.URL, 3)

	payments, err := m.ScanBTCAddress(context.Background(), WatchedAddress{Address: address}, 101)
	if err != nil {
		t.Fatalf("ScanBTCAddress() error = %v", err)
	}
	if len(payments) != 1 || payments[0].Confirmations != 2 || payments[0].Status != StatusConfirming {
		t.Fatalf("payments = %#v, want one confirming payment with 2 confirmations", payments)
	}

	payments, err = m.ScanBTCAddress(context.Background(), WatchedAddress{Address: address}, 99)
	if err != nil {
		t.Fatalf("ScanBTCAddress() with lagging tip error = %v", err)
	}
	if len(payments) != 1 || payments[0].Confirmations != 0 || payments[0].Status != StatusConfirming {
		t.Fatalf("payments = %#v, want 0 confirmations", payments)
	}
}

func TestScanBTCAddressRejectsEmptyAddressAndNegativeTip(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server should not be called for invalid arguments")
	}))
	defer server.Close()
	m := newTestMonitor(t, server.URL, 1)

	if _, err := m.ScanBTCAddress(context.Background(), WatchedAddress{}, 1); err == nil {
		t.Fatal("empty address: expected error")
	}
	if _, err := m.ScanBTCAddress(context.Background(), WatchedAddress{Address: "addr"}, -1); err == nil {
		t.Fatal("negative tip: expected error")
	}
}

func TestScanBTCAddressPaginatesConfirmedTransactions(t *testing.T) {
	const address = "bc1qpageaddress"
	var firstPageCalls, nextPageCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/address/"+address+"/txs":
			firstPageCalls++
			page := make([]any, esploraChainPage)
			for i := range page {
				page[i] = txJSON(fmt.Sprintf("tx-%02d", i), address, 100, true, 100, "external")
			}
			writeJSON(t, w, page)
		case r.URL.Path == "/address/"+address+"/txs/chain/tx-24":
			nextPageCalls++
			writeJSON(t, w, []any{
				txJSON("tx-25", address, 200, true, 100, "external"),
				txJSON("tx-26", address, 300, true, 100, "external"),
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	m := newTestMonitor(t, server.URL, 1)

	payments, err := m.ScanBTCAddress(context.Background(), WatchedAddress{Address: address}, 100)
	if err != nil {
		t.Fatalf("ScanBTCAddress() error = %v", err)
	}
	if len(payments) != 27 {
		t.Fatalf("got %d payments, want 27", len(payments))
	}
	if firstPageCalls != 1 || nextPageCalls != 1 {
		t.Fatalf("page requests = first:%d next:%d, want 1 each", firstPageCalls, nextPageCalls)
	}
}

func TestScanBTCAddressPaginationLimit(t *testing.T) {
	const address = "bc1qtoo-many"
	var nextPageCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := make([]any, esploraChainPage)
		for i := range page {
			page[i] = txJSON(fmt.Sprintf("tx-%d-%d", nextPageCalls, i), address, 1, true, 10, "external")
		}
		if strings.Contains(r.URL.Path, "/chain/") {
			nextPageCalls++
		}
		writeJSON(t, w, page)
	}))
	defer server.Close()
	m := newTestMonitor(t, server.URL, 1)

	if _, err := m.ScanBTCAddress(context.Background(), WatchedAddress{Address: address}, 10); err == nil || !strings.Contains(err.Error(), "pagination limit") {
		t.Fatalf("ScanBTCAddress() error = %v, want pagination limit error", err)
	}
	if nextPageCalls != maxChainPages {
		t.Fatalf("next page calls = %d, want %d", nextPageCalls, maxChainPages)
	}
}

func TestTransactionsHTTPAndMalformedJSONErrors(t *testing.T) {
	t.Run("HTTP error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "oops", http.StatusServiceUnavailable)
		}))
		defer server.Close()
		m := newTestMonitor(t, server.URL, 1)
		if _, err := m.transactions(context.Background(), "address"); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("transactions() error = %v, want HTTP 503", err)
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("{"))
		}))
		defer server.Close()
		m := newTestMonitor(t, server.URL, 1)
		if _, err := m.transactions(context.Background(), "address"); err == nil || !strings.Contains(err.Error(), "decode") {
			t.Fatalf("transactions() error = %v, want decode error", err)
		}
	})
}

func TestOrderStatus(t *testing.T) {
	tests := []struct {
		name     string
		payments []Payment
		expected int64
		want     string
	}{
		{name: "waiting", expected: 2000, want: OrderWaiting},
		{name: "underpaid", expected: 2000, payments: []Payment{{AmountSatoshi: 1000, Status: StatusReady, Confirmed: true}}, want: OrderUnderpaid},
		{name: "completed by one ready output", expected: 2000, payments: []Payment{{AmountSatoshi: 2000, Status: StatusReady, Confirmed: true}}, want: OrderCompleted},
		{name: "completed by multiple ready outputs", expected: 2000, payments: []Payment{{AmountSatoshi: 900, Status: StatusReady}, {AmountSatoshi: 1100, Status: StatusReady}}, want: OrderCompleted},
		{name: "confirming total confirmed enough", expected: 2000, payments: []Payment{{AmountSatoshi: 1000, Status: StatusReady, Confirmed: true}, {AmountSatoshi: 1000, Status: StatusConfirming, Confirmed: true}}, want: OrderConfirming},
		{name: "detected enough mempool only", expected: 2000, payments: []Payment{{AmountSatoshi: 2000, Status: StatusMempool}}, want: OrderDetected},
		{name: "non-positive expected never completed", expected: 0, payments: []Payment{{AmountSatoshi: 2000, Status: StatusReady, Confirmed: true}}, want: OrderUnderpaid},
		{name: "negative outputs ignored", expected: 100, payments: []Payment{{AmountSatoshi: -1000, Status: StatusReady}}, want: OrderWaiting},
		{name: "saturating sum avoids overflow", expected: 100, payments: []Payment{{AmountSatoshi: int64(^uint64(0) >> 1), Status: StatusReady}, {AmountSatoshi: 1, Status: StatusReady}}, want: OrderCompleted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OrderStatus(tt.payments, tt.expected); got != tt.want {
				t.Fatalf("OrderStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormatBTC(t *testing.T) {
	tests := []struct {
		satoshi int64
		want    string
	}{
		{0, "0.00000000"},
		{1, "0.00000001"},
		{100_000_000, "1.00000000"},
		{123_456_789, "1.23456789"},
		{-1, "-0.00000001"},
		{-100_000_000, "-1.00000000"},
		{int64(-1 << 63), "-92233720368.54775808"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.satoshi), func(t *testing.T) {
			if got := FormatBTC(tt.satoshi); got != tt.want {
				t.Fatalf("FormatBTC(%d) = %q, want %q", tt.satoshi, got, tt.want)
			}
		})
	}
}

func TestScanBtcAddressCompatibilityMethod(t *testing.T) {
	const address = "bc1qcompat"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, []any{txJSON("tx", address, 500, false, 0, "external")})
	}))
	defer server.Close()
	m := newTestMonitor(t, server.URL, 1)
	payments, err := m.ScanBtcAddress(context.Background(), address, 100)
	if err != nil {
		t.Fatalf("ScanBtcAddress() error = %v", err)
	}
	if len(payments) != 1 || payments[0].Address != address {
		t.Fatalf("payments = %#v, want one payment for %s", payments, address)
	}
}

func TestTipBTCHeightCompatibilityAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/blocks/tip/height" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("840123\n"))
	}))
	defer server.Close()

	m := newTestMonitor(t, server.URL, 2)
	height, err := m.TipBTCHeight(context.Background())
	if err != nil {
		t.Fatalf("TipBTCHeight() error = %v", err)
	}
	if height != 840123 {
		t.Fatalf("TipBTCHeight() = %d, want 840123", height)
	}
}
