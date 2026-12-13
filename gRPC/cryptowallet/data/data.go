// Package data contains the public configuration and result types shared by
// the EVM monitor and application layers. The monitor's mutable runtime state
// belongs to package ethereummonitor, not here.
package data

import (
	"net/http"
	"time"
)

type PaymentStatus string

const (
	StatusMempool    PaymentStatus = "mempool"
	StatusConfirming PaymentStatus = "confirming"
	StatusReady      PaymentStatus = "ready"
	StatusReorged    PaymentStatus = "reorged"
)

// WatchedAddress is an EVM address to monitor. If Networks is empty, it is
// checked on every configured network. StartBlock is an optional per-address
// backfill cursor; StartBlockSet allows an explicit start at block zero.
type WatchedAddress struct {
	Address       string
	OrderID       string
	Networks      []string
	StartBlock    uint64
	StartBlockSet bool
}

// Payment describes an incoming native-coin, internal-call, or ERC-20 transfer.
// AmountWei stores the smallest asset unit as a base-10 integer string.
type Payment struct {
	ID            string
	OrderID       string
	Address       string
	TxID          string
	LogIndex      uint32
	TraceAddress  string
	AmountWei     string
	TokenAddress  string
	TokenSymbol   string
	TokenDecimals uint8
	Network       string
	ChainID       uint64
	BlockHash     string
	Confirmed     bool
	BlockHeight   int64
	Confirmations int64
	Status        PaymentStatus
}

type TokenConfig struct {
	Address  string
	Symbol   string
	Decimals uint8
}

// NetworkConfig describes one EVM-compatible chain. Network.Name is the exact
// network key used by orders in the database.
type NetworkConfig struct {
	Name                   string
	ChainID                uint64
	ExplorerURL            string
	RPCURL                 string
	RPCURLs                []string
	StartBlock             uint64
	StartBlockSet          bool
	NativeSymbol           string
	NativeDecimals         uint8
	Tokens                 []TokenConfig
	RequiredConfirmations  int64
	FinalityTag            string
	TraceInternalTransfers bool
	DisableDefaultTokens   bool
}

type Config struct {
	Networks []NetworkConfig
	// BaseURL is retained for bitcoinmonitor compatibility; EVM scanning uses Networks[].RPCURLs.
	BaseURL                 string
	HTTPClient              *http.Client
	RequiredConfirmations   int64
	MaxBlocksPerScan        uint64
	MaxAddressesPerLogQuery int
	ReorgWindow             uint64
	RPCRetries              int
	RetryBaseDelay          time.Duration
}

// Check identifies the exact asset and network expected for an order.
// Sum is the expected amount in the asset's smallest unit.
type Check struct {
	Sum          string
	Addr         string
	Network      string
	ChainID      uint64
	TokenAddress string
	OrderID      string
	ReceivedSum  string
	Overpaid     bool
	PayConfirm   bool
}

type BlockCheckpoint struct {
	Number uint64
	Hash   string
}

type NetworkCheckpoint struct {
	Network             string
	ChainID             uint64
	NextBlock           uint64
	CursorInitialized   bool
	AddressStarts       map[string]uint64
	AddressCursors      map[string]uint64
	AddressBackfillEnds map[string]uint64
	RecentBlocks        []BlockCheckpoint
	Pending             []Payment
	RecentPayments      []Payment
}
