// Package ethereummonitor scans EVM-compatible networks for incoming native
// coin transfers and configured ERC-20 Transfer events using JSON-RPC.
//
// The package intentionally does not own persistence. Applications should
// persist NetworkCheckpoint values together with any returned Payment updates
// in their own database, then restore checkpoints after a restart.
package ethereummonitor

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"Server/cryptowallet/data"
)

// Public data types are shared with the application through package data.
type PaymentStatus = data.PaymentStatus
type WatchedAddress = data.WatchedAddress
type Payment = data.Payment
type TokenConfig = data.TokenConfig
type NetworkConfig = data.NetworkConfig
type Config = data.Config
type Check = data.Check
type BlockCheckpoint = data.BlockCheckpoint
type NetworkCheckpoint = data.NetworkCheckpoint

const (
	StatusMempool    = data.StatusMempool
	StatusConfirming = data.StatusConfirming
	StatusReady      = data.StatusReady
	StatusReorged    = data.StatusReorged
)

// Monitor owns the mutable state used while scanning configured EVM chains.
type Monitor struct {
	client                  *http.Client
	requiredConfirmations   int64
	maxBlocksPerScan        uint64
	maxAddressesPerLogQuery int
	reorgWindow             uint64
	rpcRetries              int
	retryBaseDelay          time.Duration
	networks                []*networkState
	networkByName           map[string]*networkState
	rpcID                   atomic.Uint64
}

type networkState struct {
	config              NetworkConfig
	mu                  sync.Mutex
	nextBlock           uint64
	cursorInitialized   bool
	addressStarts       map[string]uint64
	addressCursors      map[string]uint64
	addressBackfillEnds map[string]uint64
	pending             map[string]Payment
	recentPayments      map[string]Payment
	recentBlocks        map[uint64]string
	tokens              map[string]TokenConfig
	rpcMu               sync.Mutex
	activeRPC           int
	verifiedEndpoints   map[int]bool
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcBlockHeader is used for eth_getBlockByNumber(..., false), where
// JSON-RPC returns transaction hashes rather than full transaction objects.
// Reorg and finality checks only need the block number and hash metadata.
type rpcBlockHeader struct {
	Number     string `json:"number"`
	Hash       string `json:"hash"`
	ParentHash string `json:"parentHash"`
}

// rpcBlock is used for eth_getBlockByNumber(..., true), which returns
// full transaction objects needed by the native-transfer scanner.
type rpcBlock struct {
	Number       string           `json:"number"`
	Hash         string           `json:"hash"`
	ParentHash   string           `json:"parentHash"`
	Transactions []rpcTransaction `json:"transactions"`
}

type rpcTransaction struct {
	Hash  string  `json:"hash"`
	From  string  `json:"from"`
	To    *string `json:"to"`
	Value string  `json:"value"`
}

type rpcReceipt struct {
	Status      string `json:"status"`
	BlockHash   string `json:"blockHash"`
	BlockNumber string `json:"blockNumber"`
}

type rpcLog struct {
	Address         string   `json:"address"`
	Topics          []string `json:"topics"`
	Data            string   `json:"data"`
	TransactionHash string   `json:"transactionHash"`
	BlockNumber     string   `json:"blockNumber"`
	BlockHash       string   `json:"blockHash"`
	LogIndex        string   `json:"logIndex"`
	Removed         bool     `json:"removed"`
}

type rpcTrace struct {
	Type            string          `json:"type"`
	Action          rpcTraceAction  `json:"action"`
	Result          *rpcTraceResult `json:"result"`
	Error           string          `json:"error"`
	TransactionHash string          `json:"transactionHash"`
	TraceAddress    []uint64        `json:"traceAddress"`
}

type rpcTraceAction struct {
	From          string `json:"from"`
	To            string `json:"to"`
	Value         string `json:"value"`
	CallType      string `json:"callType"`
	RefundAddress string `json:"refundAddress"`
	Balance       string `json:"balance"`
}

type rpcTraceResult struct {
	Address string `json:"address"`
}

type watchedRegistration struct {
	address    WatchedAddress
	key        string
	startBlock uint64
}

// WithDefaults fills monitor-wide defaults without inventing RPC endpoints or
// silently selecting chains. The caller must explicitly configure Networks.
func WithDefaults(cfg Config) Config {
	if cfg.RequiredConfirmations <= 0 {
		cfg.RequiredConfirmations = 12
	}
	if cfg.MaxBlocksPerScan == 0 {
		cfg.MaxBlocksPerScan = 100
	}
	if cfg.MaxAddressesPerLogQuery <= 0 {
		cfg.MaxAddressesPerLogQuery = 100
	}
	if cfg.ReorgWindow == 0 {
		cfg.ReorgWindow = 64
	}
	if cfg.RetryBaseDelay <= 0 {
		cfg.RetryBaseDelay = 250 * time.Millisecond
	}
	for i := range cfg.Networks {
		if cfg.Networks[i].NativeSymbol == "" {
			cfg.Networks[i].NativeSymbol = "ETH"
		}
		if cfg.Networks[i].NativeDecimals == 0 {
			cfg.Networks[i].NativeDecimals = 18
		}
		if cfg.Networks[i].RequiredConfirmations == 0 {
			cfg.Networks[i].RequiredConfirmations = cfg.RequiredConfirmations
		}
	}
	return cfg
}

const (
	WeiPerETH = "1000000000000000000"

	// Transfer(address,address,uint256)
	erc20TransferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

	maxRPCResponseBytes = 50 << 20
)

// New creates a monitor. If cfg omits global values, standard defaults are
// applied. Network chain IDs are verified against every RPC endpoint before it
// is used for scanning.
func New(cfg Config) (*Monitor, error) {
	cfg = WithDefaults(cfg)
	if len(cfg.Networks) == 0 {
		return nil, fmt.Errorf("no EVM networks configured: set RPC URL environment variables or provide Config.Networks")
	}
	if cfg.RequiredConfirmations < 1 {
		return nil, fmt.Errorf("required confirmations must be >= 1")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	maxBlocks := cfg.MaxBlocksPerScan
	if maxBlocks == 0 {
		maxBlocks = 100
	}
	maxAddresses := cfg.MaxAddressesPerLogQuery
	if maxAddresses <= 0 {
		maxAddresses = 100
	}
	reorgWindow := cfg.ReorgWindow
	if reorgWindow == 0 {
		reorgWindow = 64
	}
	retries := cfg.RPCRetries
	if retries < 0 {
		retries = 0
	}
	retryDelay := cfg.RetryBaseDelay
	if retryDelay <= 0 {
		retryDelay = 250 * time.Millisecond
	}

	m := &Monitor{
		client:                  client,
		requiredConfirmations:   cfg.RequiredConfirmations,
		maxBlocksPerScan:        maxBlocks,
		maxAddressesPerLogQuery: maxAddresses,
		reorgWindow:             reorgWindow,
		rpcRetries:              retries,
		retryBaseDelay:          retryDelay,
		networkByName:           make(map[string]*networkState),
	}

	for _, network := range cfg.Networks {
		network.Name = strings.TrimSpace(network.Name)
		if network.Name == "" {
			return nil, fmt.Errorf("network name is required")
		}
		key := strings.ToLower(network.Name)
		if _, exists := m.networkByName[key]; exists {
			return nil, fmt.Errorf("duplicate network name %q", network.Name)
		}
		if network.ChainID == 0 {
			return nil, fmt.Errorf("network %q: chain ID must be > 0", network.Name)
		}
		rpcURLs := append([]string(nil), network.RPCURLs...)
		if len(rpcURLs) == 0 && strings.TrimSpace(network.RPCURL) != "" {
			rpcURLs = []string{network.RPCURL}
		}
		if len(rpcURLs) == 0 {
			return nil, fmt.Errorf("network %q: at least one RPC URL is required", network.Name)
		}
		cleanURLs := make([]string, 0, len(rpcURLs))
		seenURLs := make(map[string]struct{})
		for _, endpoint := range rpcURLs {
			endpoint = strings.TrimSpace(endpoint)
			if err := validateRPCURL(endpoint); err != nil {
				return nil, fmt.Errorf("network %q: %w", network.Name, err)
			}
			if _, exists := seenURLs[endpoint]; exists {
				continue
			}
			seenURLs[endpoint] = struct{}{}
			cleanURLs = append(cleanURLs, endpoint)
		}
		if len(cleanURLs) == 0 {
			return nil, fmt.Errorf("network %q: no usable RPC URLs", network.Name)
		}
		network.RPCURLs = cleanURLs
		network.RPCURL = cleanURLs[0]
		if network.NativeSymbol == "" {
			network.NativeSymbol = "ETH"
		}
		if network.NativeDecimals == 0 {
			network.NativeDecimals = 18
		}
		if network.RequiredConfirmations == 0 {
			network.RequiredConfirmations = cfg.RequiredConfirmations
		}
		if network.RequiredConfirmations < 1 {
			return nil, fmt.Errorf("network %q: required confirmations must be >= 1", network.Name)
		}
		network.FinalityTag = strings.ToLower(strings.TrimSpace(network.FinalityTag))
		if network.FinalityTag != "" && network.FinalityTag != "safe" && network.FinalityTag != "finalized" {
			return nil, fmt.Errorf("network %q: FinalityTag must be safe, finalized, or empty", network.Name)
		}

		ns := &networkState{
			config:              network,
			nextBlock:           network.StartBlock,
			cursorInitialized:   network.StartBlock > 0 || network.StartBlockSet,
			addressStarts:       make(map[string]uint64),
			addressCursors:      make(map[string]uint64),
			addressBackfillEnds: make(map[string]uint64),
			pending:             make(map[string]Payment),
			recentPayments:      make(map[string]Payment),
			recentBlocks:        make(map[uint64]string),
			tokens:              make(map[string]TokenConfig),
			verifiedEndpoints:   make(map[int]bool),
		}
		for _, token := range network.Tokens {
			address, err := normalizeAddress(token.Address)
			if err != nil {
				return nil, fmt.Errorf("network %q token: %w", network.Name, err)
			}
			if _, exists := ns.tokens[address]; exists {
				return nil, fmt.Errorf("network %q: duplicate token contract %s", network.Name, address)
			}
			token.Address = address
			if token.Symbol == "" {
				token.Symbol = "TOKEN"
			}
			ns.tokens[address] = token
		}

		m.networks = append(m.networks, ns)
		m.networkByName[key] = ns
	}
	return m, nil
}

func validateRPCURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("RPC URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid RPC URL: %w", err)
	}
	localHTTP := parsed.Scheme == "http" &&
		(parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" || parsed.Hostname() == "::1")
	if parsed.Host == "" || (parsed.Scheme != "https" && !localHTTP) {
		return fmt.Errorf("invalid RPC URL: use https (http only for localhost)")
	}
	return nil
}

func normalizeAddress(address string) (string, error) {
	address = strings.TrimSpace(address)
	if len(address) != 42 || !strings.HasPrefix(strings.ToLower(address), "0x") {
		return "", fmt.Errorf("invalid EVM address %q: expected 0x followed by 40 hex characters", address)
	}
	if _, err := hex.DecodeString(address[2:]); err != nil {
		return "", fmt.Errorf("invalid EVM address %q: %w", address, err)
	}
	return strings.ToLower(address), nil
}

func (m *Monitor) network(name string) (*networkState, error) {
	ns := m.networkByName[strings.ToLower(strings.TrimSpace(name))]
	if ns == nil {
		return nil, fmt.Errorf("unknown network %q", name)
	}
	return ns, nil
}

// GetChainID returns the chain ID reported by a verified RPC endpoint.
func (m *Monitor) GetChainID(ctx context.Context, network string) (uint64, error) {
	ns, err := m.network(network)
	if err != nil {
		return 0, err
	}
	return ns.getChainID(ctx, m)
}

// GetTipHeight returns the latest block number reported by the selected chain.
func (m *Monitor) GetTipHeight(ctx context.Context, network string) (uint64, error) {
	ns, err := m.network(network)
	if err != nil {
		return 0, err
	}
	return ns.getTipHeight(ctx, m)
}

// NextBlock returns the network high-water mark used when a new address is
// first registered. Per-address cursors are available through Snapshot.
func (m *Monitor) NextBlock(network string) (uint64, error) {
	ns, err := m.network(network)
	if err != nil {
		return 0, err
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return ns.nextBlock, nil
}

// SetNextBlock restores or changes the network high-water mark. Prefer
// RestoreCheckpoint when per-address cursors and reorg data are also stored.
func (m *Monitor) SetNextBlock(network string, block uint64) error {
	ns, err := m.network(network)
	if err != nil {
		return err
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	ns.nextBlock = block
	ns.cursorInitialized = true
	return nil
}

// PendingPayments returns payments that have not yet reached the network's
// configured confirmation/finality threshold.
func (m *Monitor) PendingPayments(network string) ([]Payment, error) {
	ns, err := m.network(network)
	if err != nil {
		return nil, err
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	result := make([]Payment, 0, len(ns.pending))
	for _, payment := range ns.pending {
		result = append(result, payment)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].BlockHeight == result[j].BlockHeight {
			return result[i].ID < result[j].ID
		}
		return result[i].BlockHeight < result[j].BlockHeight
	})
	return result, nil
}

// RestorePending restores pending payment records when the application stores
// them separately. RestoreCheckpoint is preferred because it restores all
// monitor state needed for reorg detection.
func (m *Monitor) RestorePending(payments []Payment) error {
	for _, payment := range payments {
		if payment.Status == StatusReady || payment.Status == StatusReorged {
			continue
		}
		ns, err := m.network(payment.Network)
		if err != nil {
			return err
		}
		ns.mu.Lock()
		key := paymentKey(payment)
		ns.pending[key] = payment
		ns.recentPayments[key] = payment
		ns.mu.Unlock()
	}
	return nil
}

// Snapshot exports the state for one network. Store this value in the
// application's database after processing Scan results.
func (m *Monitor) Snapshot(network string) (NetworkCheckpoint, error) {
	ns, err := m.network(network)
	if err != nil {
		return NetworkCheckpoint{}, err
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()

	checkpoint := NetworkCheckpoint{
		Network:             ns.config.Name,
		ChainID:             ns.config.ChainID,
		NextBlock:           ns.nextBlock,
		CursorInitialized:   ns.cursorInitialized,
		AddressStarts:       make(map[string]uint64, len(ns.addressStarts)),
		AddressCursors:      make(map[string]uint64, len(ns.addressCursors)),
		AddressBackfillEnds: make(map[string]uint64, len(ns.addressBackfillEnds)),
	}
	for key, value := range ns.addressStarts {
		checkpoint.AddressStarts[key] = value
	}
	for key, value := range ns.addressCursors {
		checkpoint.AddressCursors[key] = value
	}
	for key, value := range ns.addressBackfillEnds {
		checkpoint.AddressBackfillEnds[key] = value
	}
	for number, hash := range ns.recentBlocks {
		checkpoint.RecentBlocks = append(checkpoint.RecentBlocks, BlockCheckpoint{Number: number, Hash: hash})
	}
	sort.Slice(checkpoint.RecentBlocks, func(i, j int) bool {
		return checkpoint.RecentBlocks[i].Number < checkpoint.RecentBlocks[j].Number
	})
	for _, payment := range ns.pending {
		checkpoint.Pending = append(checkpoint.Pending, payment)
	}
	for _, payment := range ns.recentPayments {
		checkpoint.RecentPayments = append(checkpoint.RecentPayments, payment)
	}
	sortPayments(checkpoint.Pending)
	sortPayments(checkpoint.RecentPayments)
	return checkpoint, nil
}

// RestoreCheckpoint restores a checkpoint previously returned by Snapshot.
func (m *Monitor) RestoreCheckpoint(checkpoint NetworkCheckpoint) error {
	ns, err := m.network(checkpoint.Network)
	if err != nil {
		return err
	}
	if checkpoint.ChainID != 0 && checkpoint.ChainID != ns.config.ChainID {
		return fmt.Errorf("checkpoint chain ID %d does not match network %q chain ID %d", checkpoint.ChainID, ns.config.Name, ns.config.ChainID)
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	hasStoredCursor := checkpoint.CursorInitialized || checkpoint.NextBlock > 0 || len(checkpoint.RecentBlocks) > 0 || len(checkpoint.AddressStarts) > 0
	if hasStoredCursor {
		ns.nextBlock = checkpoint.NextBlock
		ns.cursorInitialized = true
	} else {
		// An empty checkpoint must not erase the configured initial scan block.
		ns.nextBlock = ns.config.StartBlock
		ns.cursorInitialized = ns.config.StartBlock > 0 || ns.config.StartBlockSet
	}
	ns.addressStarts = make(map[string]uint64, len(checkpoint.AddressStarts))
	for key, value := range checkpoint.AddressStarts {
		ns.addressStarts[key] = value
	}
	ns.addressCursors = make(map[string]uint64, len(checkpoint.AddressCursors))
	for key, value := range checkpoint.AddressCursors {
		if _, hasEnd := checkpoint.AddressBackfillEnds[key]; hasEnd {
			ns.addressCursors[key] = value
		}
	}
	ns.addressBackfillEnds = make(map[string]uint64, len(checkpoint.AddressBackfillEnds))
	for key, value := range checkpoint.AddressBackfillEnds {
		ns.addressBackfillEnds[key] = value
	}
	ns.recentBlocks = make(map[uint64]string, len(checkpoint.RecentBlocks))
	for _, block := range checkpoint.RecentBlocks {
		if block.Hash == "" {
			continue
		}
		ns.recentBlocks[block.Number] = strings.ToLower(block.Hash)
	}
	ns.pending = make(map[string]Payment, len(checkpoint.Pending))
	for _, payment := range checkpoint.Pending {
		if payment.Status != StatusReady && payment.Status != StatusReorged {
			ns.pending[paymentKey(payment)] = payment
		}
	}
	ns.recentPayments = make(map[string]Payment, len(checkpoint.RecentPayments)+len(checkpoint.Pending))
	for _, payment := range checkpoint.RecentPayments {
		if payment.Status != StatusReorged {
			ns.recentPayments[paymentKey(payment)] = payment
		}
	}
	for key, payment := range ns.pending {
		ns.recentPayments[key] = payment
	}
	return nil
}

func (ns *networkState) getChainID(ctx context.Context, m *Monitor) (uint64, error) {
	var result string
	if err := ns.call(ctx, m, "eth_chainId", []any{}, &result); err != nil {
		return 0, err
	}
	return parseHexUint64(result)
}

func (ns *networkState) getTipHeight(ctx context.Context, m *Monitor) (uint64, error) {
	var result string
	if err := ns.call(ctx, m, "eth_blockNumber", []any{}, &result); err != nil {
		return 0, err
	}
	return parseHexUint64(result)
}

func (ns *networkState) getBlock(ctx context.Context, m *Monitor, blockTag string) (rpcBlockHeader, error) {
	var block rpcBlockHeader
	if err := ns.call(ctx, m, "eth_getBlockByNumber", []any{blockTag, false}, &block); err != nil {
		return rpcBlockHeader{}, err
	}
	return block, nil
}

func (ns *networkState) rpcCallAt(ctx context.Context, m *Monitor, endpoint, method string, params any, result any) error {
	requestBody, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      m.rpcID.Add(1),
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return fmt.Errorf("encode RPC request %s: %w", method, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRPCResponseBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxRPCResponseBytes {
		return fmt.Errorf("RPC response for %s exceeds %d bytes", method, maxRPCResponseBytes)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("RPC HTTP %d for %s: %s", resp.StatusCode, method, strings.TrimSpace(string(body)))
	}

	var envelope rpcResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode RPC response for %s: %w", method, err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("RPC %s error %d: %s", method, envelope.Error.Code, envelope.Error.Message)
	}
	if len(envelope.Result) == 0 || bytes.Equal(envelope.Result, []byte("null")) {
		return fmt.Errorf("RPC %s returned null result", method)
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("decode RPC result for %s: %w", method, err)
	}
	return nil
}

func (ns *networkState) verifyEndpoint(ctx context.Context, m *Monitor, index int) error {
	ns.rpcMu.Lock()
	verified := ns.verifiedEndpoints[index]
	ns.rpcMu.Unlock()
	if verified {
		return nil
	}

	var result string
	if err := ns.rpcCallWithRetry(ctx, m, index, "eth_chainId", []any{}, &result); err != nil {
		return fmt.Errorf("verify RPC endpoint %d: %w", index, err)
	}
	chainID, err := parseHexUint64(result)
	if err != nil {
		return fmt.Errorf("RPC endpoint %d returned invalid chain ID: %w", index, err)
	}
	if chainID != ns.config.ChainID {
		return fmt.Errorf("RPC endpoint %d chain ID mismatch: configured %d, endpoint reports %d", index, ns.config.ChainID, chainID)
	}
	ns.rpcMu.Lock()
	ns.verifiedEndpoints[index] = true
	ns.rpcMu.Unlock()
	return nil
}

func (ns *networkState) rpcCallWithRetry(ctx context.Context, m *Monitor, index int, method string, params any, result any) error {
	var lastErr error
	for attempt := 0; attempt <= m.rpcRetries; attempt++ {
		if err := ns.rpcCallAt(ctx, m, ns.config.RPCURLs[index], method, params, result); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < m.rpcRetries {
			if err := sleepContext(ctx, backoff(m.retryBaseDelay, attempt)); err != nil {
				return err
			}
		}
	}
	return lastErr
}

func (ns *networkState) call(ctx context.Context, m *Monitor, method string, params any, result any) error {
	count := len(ns.config.RPCURLs)
	if count == 0 {
		return fmt.Errorf("network %q has no RPC endpoints", ns.config.Name)
	}
	ns.rpcMu.Lock()
	start := ns.activeRPC
	ns.rpcMu.Unlock()
	var failures []error
	for offset := 0; offset < count; offset++ {
		index := (start + offset) % count
		if err := ns.verifyEndpoint(ctx, m, index); err != nil {
			failures = append(failures, fmt.Errorf("endpoint %d: %w", index, err))
			continue
		}
		if err := ns.rpcCallWithRetry(ctx, m, index, method, params, result); err != nil {
			failures = append(failures, fmt.Errorf("endpoint %d: %w", index, err))
			continue
		}
		ns.rpcMu.Lock()
		ns.activeRPC = index
		ns.rpcMu.Unlock()
		return nil
	}
	return fmt.Errorf("all RPC endpoints failed for %s: %w", method, errors.Join(failures...))
}

func backoff(base time.Duration, attempt int) time.Duration {
	delay := base
	for i := 0; i < attempt && delay < 5*time.Second; i++ {
		delay *= 2
	}
	if delay > 5*time.Second {
		delay = 5 * time.Second
	}
	return delay
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Scan checks the configured networks. It returns newly detected payments,
// confirmation updates, and StatusReorged events. Pass the complete current
// address set on every call. Newly added addresses should set StartBlock to a
// block at or before the first time they could receive funds.
func (m *Monitor) ScanEthAddress(ctx context.Context, addresses []WatchedAddress) ([]Payment, error) {
	payments := make([]Payment, 0)

	for _, watched := range addresses {
		if _, err := normalizeAddress(watched.Address); err != nil {
			return nil, fmt.Errorf("watched address: %w", err)
		}
		for _, network := range watched.Networks {
			if _, err := m.network(network); err != nil {
				return nil, fmt.Errorf("address %s: %w", watched.Address, err)
			}
		}
	}

	for _, ns := range m.networks {
		registrations, err := watchedForNetwork(addresses, ns)
		if err != nil {
			return payments, err
		}
		ns.mu.Lock()
		networkPayments, scanErr := m.scanNetwork(ctx, ns, registrations)
		ns.mu.Unlock()
		payments = append(payments, networkPayments...)
		if scanErr != nil {
			return payments, fmt.Errorf("scan network %s: %w", ns.config.Name, scanErr)
		}
	}
	return payments, nil
}

func watchedForNetwork(addresses []WatchedAddress, ns *networkState) (map[string][]watchedRegistration, error) {
	result := make(map[string][]watchedRegistration)
	positions := make(map[string]map[string]int)
	for _, watched := range addresses {
		include := len(watched.Networks) == 0
		for _, configured := range watched.Networks {
			if strings.EqualFold(strings.TrimSpace(configured), ns.config.Name) {
				include = true
				break
			}
		}
		if !include {
			continue
		}
		normalized, err := normalizeAddress(watched.Address)
		if err != nil {
			return nil, err
		}
		key := addressCursorKey(normalized, watched.OrderID)
		if positions[normalized] == nil {
			positions[normalized] = make(map[string]int)
		}
		if index, exists := positions[normalized][key]; exists {
			existing := result[normalized][index].address
			if existing.StartBlock != watched.StartBlock || existing.StartBlockSet != watched.StartBlockSet {
				return nil, fmt.Errorf("address %s order %q is registered more than once with different start blocks", normalized, watched.OrderID)
			}
			continue
		}
		positions[normalized][key] = len(result[normalized])
		result[normalized] = append(result[normalized], watchedRegistration{
			address: WatchedAddress{
				Address: normalized, OrderID: watched.OrderID,
				Networks:   append([]string(nil), watched.Networks...),
				StartBlock: watched.StartBlock, StartBlockSet: watched.StartBlockSet,
			},
			key: key,
		})
	}
	return result, nil
}

func addressCursorKey(address, orderID string) string {
	return strings.ToLower(address) + "|" + orderID
}

func paymentKey(payment Payment) string {
	return payment.ID + "\x00" + payment.OrderID
}

func (m *Monitor) scanNetwork(ctx context.Context, ns *networkState, watched map[string][]watchedRegistration) ([]Payment, error) {
	chainID, err := ns.getChainID(ctx, m)
	if err != nil {
		return nil, fmt.Errorf("get chain ID: %w", err)
	}
	if chainID != ns.config.ChainID {
		return nil, fmt.Errorf("RPC endpoint chain ID mismatch: configured %d, endpoint reports %d", ns.config.ChainID, chainID)
	}

	tip, err := ns.getTipHeight(ctx, m)
	if err != nil {
		return nil, fmt.Errorf("get block height: %w", err)
	}
	confirmTip := tip
	if !ns.cursorInitialized {
		// A zero StartBlock without StartBlockSet means "start now", not "scan
		// the entire chain from genesis". Explicit historical scans can still
		// be requested through NetworkConfig.StartBlockSet or per-address StartBlock.
		ns.nextBlock = tip
		ns.cursorInitialized = true
	}
	if ns.config.FinalityTag != "" {
		block, err := ns.getBlock(ctx, m, ns.config.FinalityTag)
		if err != nil {
			return nil, fmt.Errorf("get %s block: %w", ns.config.FinalityTag, err)
		}
		confirmTip, err = parseHexUint64(block.Number)
		if err != nil {
			return nil, fmt.Errorf("parse %s block number: %w", ns.config.FinalityTag, err)
		}
	}

	payments, err := m.checkReorg(ctx, ns, tip)
	if err != nil {
		return payments, fmt.Errorf("check reorg: %w", err)
	}
	payments = append(payments, updatePending(ns, confirmTip, ns.config.RequiredConfirmations)...)
	if len(watched) == 0 {
		// Keep confirmation and reorg tracking alive after the application
		// removes completed/expired addresses from its active watch list.
		m.pruneReorgState(ns, tip)
		return payments, nil
	}

	// Register each address once. The main network cursor is independent from
	// historical backfill cursors so an old/new address cannot hold up scanning
	// current blocks for every other customer.
	for address, refs := range watched {
		for index := range refs {
			ref := &refs[index]
			if start, exists := ns.addressStarts[ref.key]; exists {
				ref.startBlock = start
				continue
			}
			start := ns.nextBlock
			if ref.address.StartBlockSet || ref.address.StartBlock > 0 {
				start = ref.address.StartBlock
			}
			ref.startBlock = start
			ns.addressStarts[ref.key] = start
			if start < ns.nextBlock {
				ns.addressCursors[ref.key] = start
				ns.addressBackfillEnds[ref.key] = ns.nextBlock // exclusive
			}
		}
		watched[address] = refs
	}

	// First scan the new network range for all currently active addresses.
	// This part always advances independently of any old-address backfills.
	if ns.nextBlock <= tip {
		from := ns.nextBlock
		to := tip
		maxSpan := m.maxBlocksPerScan - 1
		if tip-from > maxSpan {
			to = from + maxSpan
		}
		newPayments, blockCheckpoints, err := m.scanRange(ctx, ns, watched, from, to, confirmTip)
		if err != nil {
			return payments, err
		}
		payments = append(payments, newPayments...)
		m.recordScanResults(ns, newPayments, blockCheckpoints, tip)
		if to < ^uint64(0) {
			ns.nextBlock = to + 1
		}
	}

	// Then do bounded historical backfills only for registrations that were
	// added behind the network cursor. Group addresses with the same range so
	// they share block and eth_getLogs requests.
	backfillPayments, err := m.scanAddressBackfills(ctx, ns, watched, tip, confirmTip)
	payments = append(payments, backfillPayments...)
	if err != nil {
		return payments, err
	}
	m.pruneReorgState(ns, tip)
	return payments, nil
}

type backfillRange struct {
	from uint64
	end  uint64 // exclusive
}

func (m *Monitor) scanAddressBackfills(
	ctx context.Context,
	ns *networkState,
	watched map[string][]watchedRegistration,
	tip uint64,
	confirmationTip uint64,
) ([]Payment, error) {
	groups := make(map[backfillRange]map[string][]watchedRegistration)
	for address, registrations := range watched {
		for _, registration := range registrations {
			from, hasCursor := ns.addressCursors[registration.key]
			end, hasEnd := ns.addressBackfillEnds[registration.key]
			if !hasCursor || !hasEnd || from >= end || from > tip {
				continue
			}
			key := backfillRange{from: from, end: end}
			if groups[key] == nil {
				groups[key] = make(map[string][]watchedRegistration)
			}
			groups[key][address] = append(groups[key][address], registration)
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}

	ranges := make([]backfillRange, 0, len(groups))
	for key := range groups {
		ranges = append(ranges, key)
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].from == ranges[j].from {
			return ranges[i].end < ranges[j].end
		}
		return ranges[i].from < ranges[j].from
	})

	payments := make([]Payment, 0)
	for _, group := range ranges {
		from := group.from
		to := group.end - 1
		if to > tip {
			to = tip
		}
		maxSpan := m.maxBlocksPerScan - 1
		if to-from > maxSpan {
			to = from + maxSpan
		}
		newPayments, blockCheckpoints, err := m.scanRange(ctx, ns, groups[group], from, to, confirmationTip)
		if err != nil {
			return payments, fmt.Errorf("backfill addresses for blocks %d-%d: %w", from, to, err)
		}
		payments = append(payments, newPayments...)
		m.recordScanResults(ns, newPayments, blockCheckpoints, tip)

		next := to
		if to < ^uint64(0) {
			next = to + 1
		}
		for _, registrations := range groups[group] {
			for _, registration := range registrations {
				if next >= group.end {
					delete(ns.addressCursors, registration.key)
					delete(ns.addressBackfillEnds, registration.key)
				} else {
					ns.addressCursors[registration.key] = next
				}
			}
		}
	}
	return payments, nil
}

func (m *Monitor) recordScanResults(ns *networkState, payments []Payment, blocks []BlockCheckpoint, tip uint64) {
	keepFrom := lowerBound(tip, m.reorgWindow)
	for _, checkpoint := range blocks {
		if checkpoint.Number >= keepFrom {
			ns.recentBlocks[checkpoint.Number] = strings.ToLower(checkpoint.Hash)
		}
	}
	for _, payment := range payments {
		key := paymentKey(payment)
		ns.recentPayments[key] = payment
		if payment.Status != StatusReady && payment.Status != StatusReorged {
			ns.pending[key] = payment
		} else {
			delete(ns.pending, key)
		}
	}
}

func (m *Monitor) pruneReorgState(ns *networkState, tip uint64) {
	pruneBefore := lowerBound(tip, m.reorgWindow)
	for number := range ns.recentBlocks {
		if number < pruneBefore {
			delete(ns.recentBlocks, number)
		}
	}
	for key, payment := range ns.recentPayments {
		if payment.BlockHeight >= 0 && uint64(payment.BlockHeight) < pruneBefore {
			delete(ns.recentPayments, key)
		}
	}
}

func lowerBound(tip, window uint64) uint64 {
	if tip >= window {
		return tip - window + 1
	}
	return 0
}

func (m *Monitor) checkReorg(ctx context.Context, ns *networkState, tip uint64) ([]Payment, error) {
	if len(ns.recentBlocks) == 0 {
		return nil, nil
	}
	numbers := make([]uint64, 0, len(ns.recentBlocks))
	for number := range ns.recentBlocks {
		numbers = append(numbers, number)
	}
	sort.Slice(numbers, func(i, j int) bool { return numbers[i] > numbers[j] })

	var rollbackFrom uint64
	mismatchFound := false
	commonAncestorFound := false
	for _, number := range numbers {
		storedHash := ns.recentBlocks[number]
		if number > tip {
			// A lagging RPC endpoint must not be mistaken for a chain reorg.
			ns.rpcMu.Lock()
			if len(ns.config.RPCURLs) > 1 {
				ns.activeRPC = (ns.activeRPC + 1) % len(ns.config.RPCURLs)
			}
			ns.rpcMu.Unlock()
			return nil, fmt.Errorf("RPC tip %d is behind saved canonical block %d; endpoint may be stale; no rollback applied", tip, number)
		}
		block, err := ns.getBlock(ctx, m, hexQuantity(number))
		if err != nil {
			return nil, fmt.Errorf("read canonical block %d: %w", number, err)
		}
		if block.Hash == "" {
			return nil, fmt.Errorf("RPC did not return canonical block %d; cannot safely determine whether a reorg occurred", number)
		}
		if block.Number != "" {
			actualNumber, numberErr := parseHexUint64(block.Number)
			if numberErr != nil || actualNumber != number {
				return nil, fmt.Errorf("RPC returned block number %q while checking canonical block %d", block.Number, number)
			}
		}
		if strings.EqualFold(block.Hash, storedHash) {
			commonAncestorFound = true
			break
		}
		rollbackFrom = number
		mismatchFound = true
	}
	if !mismatchFound {
		return nil, nil
	}
	if !commonAncestorFound && len(numbers) > 0 {
		rollbackFrom = numbers[len(numbers)-1]
	}

	updates := make([]Payment, 0)
	for key, payment := range ns.recentPayments {
		if payment.BlockHeight >= 0 && uint64(payment.BlockHeight) >= rollbackFrom {
			payment.Status = StatusReorged
			payment.Confirmed = false
			payment.Confirmations = 0
			updates = append(updates, payment)
			delete(ns.recentPayments, key)
			delete(ns.pending, key)
		}
	}
	for key, cursor := range ns.addressCursors {
		end := ns.addressBackfillEnds[key]
		if end <= rollbackFrom {
			continue
		}
		if cursor >= rollbackFrom {
			// All historical blocks before rollbackFrom were already scanned;
			// the network cursor will rescan from rollbackFrom onward.
			delete(ns.addressCursors, key)
			delete(ns.addressBackfillEnds, key)
		} else {
			// Finish only the older part; don't overlap the main rescan range.
			ns.addressBackfillEnds[key] = rollbackFrom
		}
	}
	if ns.nextBlock > rollbackFrom {
		ns.nextBlock = rollbackFrom
	}
	for number := range ns.recentBlocks {
		if number >= rollbackFrom {
			delete(ns.recentBlocks, number)
		}
	}
	sortPayments(updates)
	return updates, nil
}

func updatePending(ns *networkState, tip uint64, required int64) []Payment {
	updates := make([]Payment, 0, len(ns.pending))
	for key, payment := range ns.pending {
		if payment.BlockHeight >= 0 {
			payment.Confirmations = confirmationCount(tip, uint64(payment.BlockHeight))
		} else {
			payment.Confirmations = 0
		}
		if payment.Confirmations >= required {
			payment.Status = StatusReady
			delete(ns.pending, key)
		} else {
			payment.Status = StatusConfirming
			ns.pending[key] = payment
		}
		ns.recentPayments[key] = payment
		updates = append(updates, payment)
	}
	sortPayments(updates)
	return updates
}

func (m *Monitor) scanRange(
	ctx context.Context,
	ns *networkState,
	watched map[string][]watchedRegistration,
	from uint64,
	to uint64,
	confirmationTip uint64,
) ([]Payment, []BlockCheckpoint, error) {
	payments := make([]Payment, 0)
	blocks := make([]BlockCheckpoint, 0)

	for blockNumber := from; ; blockNumber++ {
		var block rpcBlock
		if err := ns.call(ctx, m, "eth_getBlockByNumber", []any{hexQuantity(blockNumber), true}, &block); err != nil {
			return nil, nil, fmt.Errorf("get block %d: %w", blockNumber, err)
		}
		if block.Hash == "" {
			return nil, nil, fmt.Errorf("block %d has no hash; cannot safely track reorgs", blockNumber)
		}
		blocks = append(blocks, BlockCheckpoint{Number: blockNumber, Hash: block.Hash})
		if blockNumber > uint64(^uint64(0)>>1) {
			return nil, nil, fmt.Errorf("block number %d exceeds Payment.BlockHeight int64 range", blockNumber)
		}

		for _, tx := range block.Transactions {
			if tx.To == nil || tx.Hash == "" {
				continue
			}
			recipient, err := normalizeAddress(*tx.To)
			if err != nil {
				continue
			}
			matched := activeRegistrations(watched[recipient], blockNumber)
			if len(matched) == 0 || strings.EqualFold(tx.From, recipient) {
				continue
			}
			amount, err := parseHexBigInt(tx.Value)
			if err != nil {
				return nil, nil, fmt.Errorf("transaction %s value: %w", tx.Hash, err)
			}
			if amount.Sign() <= 0 {
				continue
			}

			// Reverted transactions do not transfer their native value.
			var receipt rpcReceipt
			if err := ns.call(ctx, m, "eth_getTransactionReceipt", []any{tx.Hash}, &receipt); err != nil {
				return nil, nil, fmt.Errorf("get receipt %s: %w", tx.Hash, err)
			}
			status, err := parseHexUint64(receipt.Status)
			if err != nil {
				return nil, nil, fmt.Errorf("transaction %s receipt status: %w", tx.Hash, err)
			}
			if status != 1 {
				continue
			}
			if receipt.BlockHash == "" || !strings.EqualFold(receipt.BlockHash, block.Hash) {
				return nil, nil, fmt.Errorf("receipt %s block hash does not match scanned block %d", tx.Hash, blockNumber)
			}
			receiptBlock, err := parseHexUint64(receipt.BlockNumber)
			if err != nil || receiptBlock != blockNumber {
				return nil, nil, fmt.Errorf("receipt %s block number does not match scanned block %d", tx.Hash, blockNumber)
			}
			paymentStatus := statusFor(confirmationTip, blockNumber, ns.config.RequiredConfirmations)
			for _, registration := range matched {
				payments = append(payments, Payment{
					ID:            fmt.Sprintf("%d:%s:native", ns.config.ChainID, strings.ToLower(tx.Hash)),
					OrderID:       registration.address.OrderID,
					Address:       registration.address.Address,
					TxID:          tx.Hash,
					AmountWei:     amount.String(),
					TokenSymbol:   ns.config.NativeSymbol,
					TokenDecimals: ns.config.NativeDecimals,
					Network:       ns.config.Name,
					ChainID:       ns.config.ChainID,
					BlockHash:     strings.ToLower(block.Hash),
					Confirmed:     true,
					BlockHeight:   int64(blockNumber),
					Confirmations: confirmationCount(confirmationTip, blockNumber),
					Status:        paymentStatus,
				})
			}
		}

		if ns.config.TraceInternalTransfers {
			tracePayments, err := m.scanInternalTraces(ctx, ns, watched, blockNumber, block.Hash, confirmationTip)
			if err != nil {
				return nil, nil, err
			}
			payments = append(payments, tracePayments...)
		}

		if blockNumber == to {
			break
		}
	}

	if len(ns.tokens) > 0 {
		blockHashes := make(map[uint64]string, len(blocks))
		for _, checkpoint := range blocks {
			blockHashes[checkpoint.Number] = checkpoint.Hash
		}
		tokenPayments, err := m.scanTokenLogs(ctx, ns, watched, from, to, confirmationTip, blockHashes)
		if err != nil {
			return nil, nil, err
		}
		payments = append(payments, tokenPayments...)
	}
	return payments, blocks, nil
}

func activeRegistrations(registrations []watchedRegistration, blockNumber uint64) []watchedRegistration {
	active := make([]watchedRegistration, 0, len(registrations))
	for _, registration := range registrations {
		if registration.startBlock <= blockNumber {
			active = append(active, registration)
		}
	}
	return active
}

func (m *Monitor) scanInternalTraces(
	ctx context.Context,
	ns *networkState,
	watched map[string][]watchedRegistration,
	blockNumber uint64,
	blockHash string,
	confirmationTip uint64,
) ([]Payment, error) {
	var traces []rpcTrace
	if err := ns.call(ctx, m, "trace_block", []any{hexQuantity(blockNumber)}, &traces); err != nil {
		return nil, fmt.Errorf("trace_block %d (internal transfer scanning is provider-specific): %w", blockNumber, err)
	}
	if blockNumber > uint64(^uint64(0)>>1) {
		return nil, fmt.Errorf("block number %d exceeds Payment.BlockHeight int64 range", blockNumber)
	}

	payments := make([]Payment, 0)
	receiptOK := make(map[string]bool)
	receiptChecked := make(map[string]bool)
	for _, trace := range traces {
		if trace.Error != "" || trace.TransactionHash == "" {
			continue
		}

		var recipient string
		var amountHex string
		var traceKind string
		switch trace.Type {
		case "call":
			// Top-level calls are already handled by the normal transaction scan.
			if trace.Action.CallType != "call" || len(trace.TraceAddress) == 0 {
				continue
			}
			recipient = trace.Action.To
			amountHex = trace.Action.Value
			traceKind = "call"
		case "create":
			// A contract creation transaction can carry value even though tx.To
			// is null and is therefore not visible to the direct-transfer scan.
			if trace.Result == nil {
				continue
			}
			recipient = trace.Result.Address
			amountHex = trace.Action.Value
			traceKind = "create"
		case "suicide":
			// Self-destruct sends the remaining balance to refundAddress.
			recipient = trace.Action.RefundAddress
			amountHex = trace.Action.Balance
			traceKind = "suicide"
		default:
			continue
		}

		recipient, err := normalizeAddress(recipient)
		if err != nil {
			continue
		}
		matched := activeRegistrations(watched[recipient], blockNumber)
		if len(matched) == 0 {
			continue
		}
		amount, err := parseHexBigInt(amountHex)
		if err != nil || amount.Sign() <= 0 {
			continue
		}
		if !receiptChecked[trace.TransactionHash] {
			var receipt rpcReceipt
			if err := ns.call(ctx, m, "eth_getTransactionReceipt", []any{trace.TransactionHash}, &receipt); err != nil {
				return nil, fmt.Errorf("get receipt for internal transfer %s: %w", trace.TransactionHash, err)
			}
			if receipt.BlockHash == "" || !strings.EqualFold(receipt.BlockHash, blockHash) {
				return nil, fmt.Errorf("internal transfer receipt %s block hash does not match scanned block %d", trace.TransactionHash, blockNumber)
			}
			receiptBlock, receiptBlockErr := parseHexUint64(receipt.BlockNumber)
			if receiptBlockErr != nil || receiptBlock != blockNumber {
				return nil, fmt.Errorf("internal transfer receipt %s block number does not match scanned block %d", trace.TransactionHash, blockNumber)
			}
			status, err := parseHexUint64(receipt.Status)
			if err != nil {
				return nil, fmt.Errorf("internal transfer transaction %s receipt status: %w", trace.TransactionHash, err)
			}
			receiptChecked[trace.TransactionHash] = true
			receiptOK[trace.TransactionHash] = status == 1
		}
		if !receiptOK[trace.TransactionHash] {
			continue
		}

		tracePath := make([]string, len(trace.TraceAddress))
		for i, step := range trace.TraceAddress {
			tracePath[i] = fmt.Sprintf("%d", step)
		}
		path := strings.Join(tracePath, ".")
		if path == "" {
			path = "root-" + traceKind
		}
		for _, registration := range matched {
			payments = append(payments, Payment{
				ID:            fmt.Sprintf("%d:%s:trace:%s", ns.config.ChainID, strings.ToLower(trace.TransactionHash), path),
				OrderID:       registration.address.OrderID,
				Address:       registration.address.Address,
				TxID:          trace.TransactionHash,
				TraceAddress:  path,
				AmountWei:     amount.String(),
				TokenSymbol:   ns.config.NativeSymbol,
				TokenDecimals: ns.config.NativeDecimals,
				Network:       ns.config.Name,
				ChainID:       ns.config.ChainID,
				BlockHash:     strings.ToLower(blockHash),
				Confirmed:     true,
				BlockHeight:   int64(blockNumber),
				Confirmations: confirmationCount(confirmationTip, blockNumber),
				Status:        statusFor(confirmationTip, blockNumber, ns.config.RequiredConfirmations),
			})
		}
	}
	return payments, nil
}

func (m *Monitor) scanTokenLogs(
	ctx context.Context,
	ns *networkState,
	watched map[string][]watchedRegistration,
	from uint64,
	to uint64,
	confirmationTip uint64,
	blockHashes map[uint64]string,
) ([]Payment, error) {
	payments := make([]Payment, 0)
	if len(watched) == 0 || len(ns.tokens) == 0 {
		return payments, nil
	}

	tokenAddresses := make([]string, 0, len(ns.tokens))
	for address := range ns.tokens {
		tokenAddresses = append(tokenAddresses, address)
	}
	sort.Strings(tokenAddresses)

	watchAddresses := make([]string, 0, len(watched))
	for address := range watched {
		watchAddresses = append(watchAddresses, address)
	}
	sort.Strings(watchAddresses)

	for start := 0; start < len(watchAddresses); start += m.maxAddressesPerLogQuery {
		end := start + m.maxAddressesPerLogQuery
		if end > len(watchAddresses) {
			end = len(watchAddresses)
		}
		topics := make([]string, 0, end-start)
		for _, address := range watchAddresses[start:end] {
			topics = append(topics, addressTopic(address))
		}
		filter := map[string]any{
			"fromBlock": hexQuantity(from),
			"toBlock":   hexQuantity(to),
			"address":   tokenAddresses,
			"topics":    []any{erc20TransferTopic, nil, topics},
		}
		var logs []rpcLog
		if err := ns.call(ctx, m, "eth_getLogs", []any{filter}, &logs); err != nil {
			return nil, fmt.Errorf("get ERC-20 logs for blocks %d-%d: %w", from, to, err)
		}
		for _, entry := range logs {
			if entry.Removed || len(entry.Topics) < 3 {
				continue
			}
			contract, err := normalizeAddress(entry.Address)
			if err != nil {
				continue
			}
			token, ok := ns.tokens[contract]
			if !ok {
				continue
			}
			recipient, err := topicToAddress(entry.Topics[2])
			if err != nil {
				continue
			}
			blockNumber, err := parseHexUint64(entry.BlockNumber)
			if err != nil {
				return nil, fmt.Errorf("ERC-20 log block number: %w", err)
			}
			canonicalHash, scanned := blockHashes[blockNumber]
			if !scanned || entry.BlockHash == "" || !strings.EqualFold(entry.BlockHash, canonicalHash) {
				return nil, fmt.Errorf("ERC-20 log %s block hash does not match scanned canonical block %d", entry.TransactionHash, blockNumber)
			}
			matched := activeRegistrations(watched[recipient], blockNumber)
			if len(matched) == 0 {
				continue
			}
			fromAddress, err := topicToAddress(entry.Topics[1])
			if err != nil || fromAddress == recipient {
				continue
			}
			amount, err := parseHexBigInt(entry.Data)
			if err != nil {
				return nil, fmt.Errorf("ERC-20 log %s data: %w", entry.TransactionHash, err)
			}
			if amount.Sign() <= 0 {
				continue
			}
			logIndex, err := parseHexUint64(entry.LogIndex)
			if err != nil || logIndex > uint64(^uint32(0)) {
				return nil, fmt.Errorf("ERC-20 log has invalid logIndex %q", entry.LogIndex)
			}
			if blockNumber > uint64(^uint64(0)>>1) {
				return nil, fmt.Errorf("block number %d exceeds Payment.BlockHeight int64 range", blockNumber)
			}
			for _, registration := range matched {
				payments = append(payments, Payment{
					ID:            fmt.Sprintf("%d:%s:%d", ns.config.ChainID, strings.ToLower(entry.TransactionHash), logIndex),
					OrderID:       registration.address.OrderID,
					Address:       registration.address.Address,
					TxID:          entry.TransactionHash,
					LogIndex:      uint32(logIndex),
					AmountWei:     amount.String(),
					TokenAddress:  contract,
					TokenSymbol:   token.Symbol,
					TokenDecimals: token.Decimals,
					Network:       ns.config.Name,
					ChainID:       ns.config.ChainID,
					BlockHash:     strings.ToLower(entry.BlockHash),
					Confirmed:     true,
					BlockHeight:   int64(blockNumber),
					Confirmations: confirmationCount(confirmationTip, blockNumber),
					Status:        statusFor(confirmationTip, blockNumber, ns.config.RequiredConfirmations),
				})
			}
		}
	}
	return payments, nil
}

func statusFor(tip, block uint64, required int64) PaymentStatus {
	if confirmationCount(tip, block) >= required {
		return StatusReady
	}
	return StatusConfirming
}

func confirmationCount(tip, block uint64) int64 {
	if tip < block {
		return 0
	}
	delta := tip - block
	maxInt64 := uint64(^uint64(0) >> 1)
	if delta >= maxInt64 {
		return int64(maxInt64)
	}
	return int64(delta + 1)
}

func addressTopic(address string) string {
	return "0x" + strings.Repeat("0", 24) + strings.TrimPrefix(strings.ToLower(address), "0x")
}

func topicToAddress(topic string) (string, error) {
	topic = strings.TrimPrefix(strings.ToLower(topic), "0x")
	if len(topic) != 64 {
		return "", fmt.Errorf("invalid indexed address topic")
	}
	return normalizeAddress("0x" + topic[24:])
}

func parseHexBigInt(value string) (*big.Int, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(strings.ToLower(value), "0x")
	if value == "" {
		return nil, fmt.Errorf("empty hexadecimal quantity")
	}
	result := new(big.Int)
	if _, ok := result.SetString(value, 16); !ok {
		return nil, fmt.Errorf("invalid hexadecimal quantity %q", value)
	}
	return result, nil
}

func parseHexUint64(value string) (uint64, error) {
	integer, err := parseHexBigInt(value)
	if err != nil {
		return 0, err
	}
	if !integer.IsUint64() {
		return 0, fmt.Errorf("hexadecimal quantity %q overflows uint64", value)
	}
	return integer.Uint64(), nil
}

func hexQuantity(value uint64) string {
	return fmt.Sprintf("0x%x", value)
}

// FormatUnits converts a base-unit integer amount to a decimal string without
// floating-point arithmetic.
func FormatUnits(amount string, decimals uint8) (string, error) {
	integer, ok := new(big.Int).SetString(strings.TrimSpace(amount), 10)
	if !ok || integer.Sign() < 0 {
		return "", fmt.Errorf("invalid non-negative base-unit amount %q", amount)
	}
	if decimals == 0 {
		return integer.String(), nil
	}
	value := integer.String()
	for len(value) <= int(decimals) {
		value = "0" + value
	}
	whole := value[:len(value)-int(decimals)]
	fraction := strings.TrimRight(value[len(value)-int(decimals):], "0")
	if fraction == "" {
		return whole, nil
	}
	return whole + "." + fraction, nil
}

// FormatETH formats a decimal-string wei amount as ETH.
func FormatETH(wei string) (string, error) { return FormatUnits(wei, 18) }

// PaymentProcessor verifies one fully-ready payment against an exact expected
// order asset. It deliberately rejects confirming and reorged payments.
// Partial-payment aggregation belongs in the application/payment layer.
func PaymentProcessor(p *Payment, c *Check) *Check {
	if c == nil {
		return nil
	}
	c.PayConfirm = false
	c.ReceivedSum = "0"
	c.Overpaid = false
	if p == nil || p.Status != StatusReady || !p.Confirmed {
		return c
	}
	paymentAmount, paymentOK := new(big.Int).SetString(strings.TrimSpace(p.AmountWei), 10)
	checkAmount, checkOK := new(big.Int).SetString(strings.TrimSpace(c.Sum), 10)
	if !paymentOK || !checkOK || paymentAmount.Sign() <= 0 || checkAmount.Sign() <= 0 {
		return c
	}
	paymentAddress, err1 := normalizeAddress(p.Address)
	checkAddress, err2 := normalizeAddress(c.Addr)
	if err1 != nil || err2 != nil || paymentAddress != checkAddress {
		return c
	}
	if strings.TrimSpace(c.Network) == "" || !strings.EqualFold(strings.TrimSpace(c.Network), p.Network) {
		return c
	}
	if c.OrderID != "" && c.OrderID != p.OrderID {
		return c
	}
	if c.ChainID != 0 && c.ChainID != p.ChainID {
		return c
	}
	paymentToken := strings.ToLower(strings.TrimSpace(p.TokenAddress))
	checkToken := strings.ToLower(strings.TrimSpace(c.TokenAddress))
	if paymentToken != checkToken {
		return c
	}
	c.ReceivedSum = paymentAmount.String()
	if paymentAmount.Cmp(checkAmount) >= 0 {
		c.PayConfirm = true
		c.Overpaid = paymentAmount.Cmp(checkAmount) > 0
	}
	return c
}

// PaymentProcessorMany aggregates multiple ready payments for one order. It
// is useful for partial payments and overpayments without requiring this
// package to own order state or a database. Duplicate Scan updates are ignored
// by payment identity (ID + OrderID).
func PaymentProcessorMany(payments []Payment, c *Check) *Check {
	if c == nil {
		return nil
	}
	c.PayConfirm = false
	c.ReceivedSum = "0"
	c.Overpaid = false
	expected, ok := new(big.Int).SetString(strings.TrimSpace(c.Sum), 10)
	if !ok || expected.Sign() <= 0 || strings.TrimSpace(c.OrderID) == "" {
		return c
	}
	wantAddress, err := normalizeAddress(c.Addr)
	if err != nil || strings.TrimSpace(c.Network) == "" {
		return c
	}
	wantNetwork := strings.ToLower(strings.TrimSpace(c.Network))
	wantToken := strings.ToLower(strings.TrimSpace(c.TokenAddress))
	total := new(big.Int)
	seen := make(map[string]struct{})
	for _, payment := range payments {
		if payment.Status != StatusReady || !payment.Confirmed ||
			!strings.EqualFold(payment.Network, wantNetwork) ||
			(c.ChainID != 0 && payment.ChainID != c.ChainID) ||
			(c.OrderID != "" && payment.OrderID != c.OrderID) ||
			strings.ToLower(strings.TrimSpace(payment.TokenAddress)) != wantToken {
			continue
		}
		address, err := normalizeAddress(payment.Address)
		if err != nil || address != wantAddress {
			continue
		}
		identity := payment.ID + "\x00" + payment.OrderID
		if payment.ID == "" {
			identity = payment.TxID + ":" + fmt.Sprint(payment.LogIndex) + ":" + payment.TraceAddress + "\x00" + payment.OrderID
		}
		if _, duplicate := seen[identity]; duplicate {
			continue
		}
		seen[identity] = struct{}{}
		amount, ok := new(big.Int).SetString(strings.TrimSpace(payment.AmountWei), 10)
		if !ok || amount.Sign() < 0 {
			continue
		}
		total.Add(total, amount)
	}
	c.ReceivedSum = total.String()
	if total.Cmp(expected) >= 0 {
		c.PayConfirm = true
		c.Overpaid = total.Cmp(expected) > 0
	}
	return c
}

func sortPayments(payments []Payment) {
	sort.Slice(payments, func(i, j int) bool {
		if payments[i].BlockHeight != payments[j].BlockHeight {
			return payments[i].BlockHeight < payments[j].BlockHeight
		}
		if payments[i].TxID != payments[j].TxID {
			return payments[i].TxID < payments[j].TxID
		}
		if payments[i].LogIndex != payments[j].LogIndex {
			return payments[i].LogIndex < payments[j].LogIndex
		}
		return payments[i].OrderID < payments[j].OrderID
	})
}

// IsRPCUnavailable reports whether all endpoint failures indicate temporary
// connectivity/rate-limit/service availability problems. It is a helper for
// applications that want to classify Scan errors for retry/alerting.
func IsRPCUnavailable(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"connection refused", "timeout", "timed out", "context canceled", "context deadline exceeded", "too many requests", "http 429", "http 502", "http 503", "http 504", "temporary", "no such host", "network is unreachable"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
