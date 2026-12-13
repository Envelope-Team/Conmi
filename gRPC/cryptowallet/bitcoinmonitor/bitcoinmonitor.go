// Package bitcoinmonitor scans Bitcoin addresses through an Esplora-compatible API.
package bitcoinmonitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const SatoshiPerBTC int64 = 100_000_000

const (
	esploraChainPage = 25
	maxChainPages    = 20
	maxResponseBytes = 10 << 20
)

// Config configures an Esplora-compatible Bitcoin API client.
type Config struct {
	BaseURL               string
	HTTPClient            *http.Client
	RequiredConfirmations int64
}

// PaymentStatus describes the confirmation state of an incoming output.
type PaymentStatus string

const (
	StatusMempool    PaymentStatus = "mempool"
	StatusConfirming PaymentStatus = "confirming"
	StatusReady      PaymentStatus = "ready"
)

// WatchedAddress is a Bitcoin address registered for an order.
type WatchedAddress struct {
	Address string
}

// Payment represents one incoming Bitcoin output (transaction + vout).
type Payment struct {
	TxID          string
	Vout          uint32
	Address       string
	AmountSatoshi int64
	Confirmed     bool
	BlockHeight   int64
	Confirmations int64
	Status        PaymentStatus
}

// Monitor reads transaction and block data from an Esplora API.
type Monitor struct {
	baseURL          string
	client           *http.Client
	minConfirmations int64
}

type bitcoinScannerContract interface {
	TipBTCHeight(context.Context) (int64, error)
	ScanBtcAddress(context.Context, string, int64) ([]Payment, error)
}

var _ bitcoinScannerContract = (*Monitor)(nil)

// New creates a monitor. Plain HTTP is permitted only for loopback hosts.
func New(cfg Config) (*Monitor, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("Bitcoin API URL is required")
	}

	parsedURL, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil {
		return nil, fmt.Errorf("invalid Bitcoin API URL: %w", err)
	}
	localHTTP := parsedURL.Scheme == "http" &&
		(parsedURL.Hostname() == "127.0.0.1" ||
			strings.EqualFold(parsedURL.Hostname(), "localhost") ||
			parsedURL.Hostname() == "::1")
	if parsedURL.Host == "" || (parsedURL.Scheme != "https" && !localHTTP) {
		return nil, fmt.Errorf("invalid Bitcoin API URL: use https (http only for localhost)")
	}
	if cfg.RequiredConfirmations < 1 {
		return nil, fmt.Errorf("required confirmations must be >= 1")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	return &Monitor{
		baseURL:          strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		client:           client,
		minConfirmations: cfg.RequiredConfirmations,
	}, nil
}

func (m *Monitor) get(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+endpoint, nil)
	if err != nil {
		return fmt.Errorf("create Bitcoin API request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("Bitcoin API request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Bitcoin API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read Bitcoin API response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("Bitcoin API response exceeds %d bytes", maxResponseBytes)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode Bitcoin API response: %w", err)
	}
	return nil
}

// TipHeight returns the latest block height reported by Esplora.
func (m *Monitor) TipHeight(ctx context.Context) (int64, error) {
	var height int64
	if err := m.get(ctx, "/blocks/tip/height", &height); err != nil {
		return 0, err
	}
	if height <= 0 {
		return 0, fmt.Errorf("invalid tip height %d", height)
	}
	return height, nil
}

// TipBTCHeight is a compatibility alias used by eventsearch.BitcoinScanner.
// TipHeight remains the preferred method for direct callers.
func (m *Monitor) TipBTCHeight(ctx context.Context) (int64, error) {
	return m.TipHeight(ctx)
}

// bitcoinTransaction is the subset of Esplora's transaction response used here.
type bitcoinTransaction struct {
	TxID string `json:"txid"`
	Vin  []struct {
		Prevout *struct {
			Address string `json:"scriptpubkey_address"`
		} `json:"prevout"`
	} `json:"vin"`
	Vout []struct {
		Address string `json:"scriptpubkey_address"`
		Value   int64  `json:"value"`
	} `json:"vout"`
	Status struct {
		Confirmed   bool  `json:"confirmed"`
		BlockHeight int64 `json:"block_height"`
	} `json:"status"`
}

// transactions returns mempool and confirmed transactions, following Esplora's
// 25-confirmed-transaction pagination. A hard page cap prevents unbounded work.
func (m *Monitor) transactions(ctx context.Context, address string) ([]bitcoinTransaction, error) {
	base := "/address/" + url.PathEscape(address) + "/txs"
	var all []bitcoinTransaction
	if err := m.get(ctx, base, &all); err != nil {
		return nil, err
	}

	confirmed, lastConfirmed := countConfirmed(all)
	for page := 0; confirmed == esploraChainPage && page < maxChainPages; page++ {
		var next []bitcoinTransaction
		endpoint := base + "/chain/" + url.PathEscape(lastConfirmed)
		if err := m.get(ctx, endpoint, &next); err != nil {
			return nil, err
		}
		all = append(all, next...)
		confirmed, lastConfirmed = countConfirmed(next)
	}
	if confirmed == esploraChainPage {
		return nil, fmt.Errorf("too many transactions on address %s: pagination limit (%d pages) reached", address, maxChainPages)
	}
	return all, nil
}

func countConfirmed(txs []bitcoinTransaction) (int, string) {
	count := 0
	last := ""
	for _, tx := range txs {
		if tx.Status.Confirmed {
			count++
			last = tx.TxID
		}
	}
	return count, last
}

// ScanBTCAddress returns every incoming output for the address. tipHeight is
// supplied by the caller so one block-height request can be shared by a scan.
func (m *Monitor) ScanBTCAddress(ctx context.Context, watched WatchedAddress, tipHeight int64) ([]Payment, error) {
	if strings.TrimSpace(watched.Address) == "" {
		return nil, fmt.Errorf("empty address")
	}
	if tipHeight < 0 {
		return nil, fmt.Errorf("invalid tip height %d", tipHeight)
	}

	txs, err := m.transactions(ctx, watched.Address)
	if err != nil {
		return nil, err
	}

	payments := make([]Payment, 0)
	seen := make(map[string]struct{})
	for _, tx := range txs {
		if tx.TxID == "" || spendsFromAddress(tx, watched.Address) {
			continue
		}
		for vout, output := range tx.Vout {
			if output.Address != watched.Address || output.Value <= 0 {
				continue
			}
			key := fmt.Sprintf("%s:%d", tx.TxID, vout)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}

			payment := Payment{
				TxID:          tx.TxID,
				Vout:          uint32(vout),
				Address:       watched.Address,
				AmountSatoshi: output.Value,
				Confirmed:     tx.Status.Confirmed,
				BlockHeight:   tx.Status.BlockHeight,
				Status:        StatusMempool,
			}
			if payment.Confirmed {
				if payment.BlockHeight > 0 && tipHeight >= payment.BlockHeight {
					payment.Confirmations = tipHeight - payment.BlockHeight + 1
				}
				payment.Status = StatusConfirming
				if payment.Confirmations >= m.minConfirmations {
					payment.Status = StatusReady
				}
			}
			payments = append(payments, payment)
		}
	}
	return payments, nil
}

// ScanBtcAddress is a compatibility spelling for callers using Btc casing.
func (m *Monitor) ScanBtcAddress(ctx context.Context, address string, tipHeight int64) ([]Payment, error) {
	return m.ScanBTCAddress(ctx, WatchedAddress{Address: address}, tipHeight)
}

func spendsFromAddress(tx bitcoinTransaction, address string) bool {
	for _, input := range tx.Vin {
		if input.Prevout != nil && input.Prevout.Address == address {
			return true
		}
	}
	return false
}

const (
	OrderWaiting    = "waiting"
	OrderDetected   = "detected"
	OrderConfirming = "confirming"
	OrderCompleted  = "completed"
	OrderUnderpaid  = "underpaid"
)

// OrderStatus computes the order status from all incoming outputs. Addition is
// saturating so malformed/extreme aggregate values cannot wrap around int64.
func OrderStatus(payments []Payment, expected int64) string {
	var ready, total int64
	anyConfirmed := false
	for _, payment := range payments {
		if payment.AmountSatoshi > 0 {
			total = saturatingAdd(total, payment.AmountSatoshi)
			if payment.Status == StatusReady {
				ready = saturatingAdd(ready, payment.AmountSatoshi)
			}
		}
		if payment.Confirmed {
			anyConfirmed = true
		}
	}

	switch {
	case expected > 0 && ready >= expected:
		return OrderCompleted
	case expected > 0 && total >= expected && anyConfirmed:
		return OrderConfirming
	case expected > 0 && total >= expected:
		return OrderDetected
	case total > 0:
		return OrderUnderpaid
	default:
		return OrderWaiting
	}
}

func saturatingAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// FormatBTC formats satoshis as BTC without floating-point arithmetic.
func FormatBTC(satoshi int64) string {
	negative := satoshi < 0
	var magnitude uint64
	if negative {
		magnitude = uint64(-(satoshi + 1)) + 1
	} else {
		magnitude = uint64(satoshi)
	}
	formatted := fmt.Sprintf("%d.%08d", magnitude/uint64(SatoshiPerBTC), magnitude%uint64(SatoshiPerBTC))
	if negative {
		return "-" + formatted
	}
	return formatted
}
