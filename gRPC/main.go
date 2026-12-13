package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"Server/cryptowallet"
	"Server/cryptowallet/bitcoinmonitor"
	"Server/cryptowallet/data"
	"Server/cryptowallet/ethereummonitor"
	"Server/database"
	"Server/eventsearch"
	"Server/logging"
	"Server/servFunc"

	"github.com/joho/godotenv"
)

// Порядок запуска:
//
//	go run . -init-db — создать базу данных (нужен PG_ADMIN_DSN)
//	go run .          — запустить Bitcoin + Ethereum/EVM мониторы и gRPC сервер
//
// Bitcoin:
//
//	BTC_NETWORK=mainnet|testnet4, xpubBit, BTC_API_URL, BTC_CONFIRMATIONS
//
// Ethereum/EVM:
//
//	xpubEth (или XPUB_ETH), ETH_NETWORKS=ethereum-mainnet,polygon-mainnet,...
//	Для каждой сети: ETH_<NETWORK>_CHAIN_ID и ETH_<NETWORK>_RPC_URL
//	(или ETH_<NETWORK>_RPC_URLS через запятую). NETWORK в именах переменных
//	заменяет дефисы на подчёркивания и переводится в верхний регистр.
//	Токены можно задать JSON-массивом в ETH_<NETWORK>_TOKENS.
//	PURCHASE_NETWORKS — необязательный JSON map: название покупки -> сеть.
//	PURCHASE_ASSETS — необязательный JSON map: название покупки -> актив.
func main() {
	initDB := flag.Bool("init-db", false, "создать базу данных crypto_payments под учётной записью PG_ADMIN_DSN и выйти")
	flag.Parse()

	if _, err := os.Stat("data.env"); err == nil {
		if err := godotenv.Load("data.env"); err != nil {
			log.Fatalf("Ошибка чтения data.env: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *initDB {
		if err := database.Prepare(ctx, os.Getenv("PG_ADMIN_DSN")); err != nil {
			log.Fatalf("Ошибка создания базы данных: %v", err)
		}
		log.Println("База данных готова. Запустите сервер без -init-db.")
		return
	}

	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	if err := logging.Init(os.Getenv("LOG_DIR")); err != nil {
		return fmt.Errorf("папка логов: %w", err)
	}

	btcNetwork, err := cryptowallet.LookupNetwork(os.Getenv("BTC_NETWORK"))
	if err != nil {
		return err
	}
	btcConfirmations, err := envInt("BTC_CONFIRMATIONS", 2)
	if err != nil {
		return err
	}
	maxOpen, err := envInt("MAX_OPEN_ORDERS", 200)
	if err != nil {
		return err
	}
	ttl, err := envDuration("ORDER_TTL", 24*time.Hour)
	if err != nil {
		return err
	}
	interval, err := envDuration("SCAN_INTERVAL", time.Minute)
	if err != nil {
		return err
	}

	btcAPIURL := strings.TrimSpace(os.Getenv("BTC_API_URL"))
	if btcAPIURL == "" {
		btcAPIURL = btcNetwork.EsploraURL
	}
	btcWallet, err := cryptowallet.NewBTCWallet(os.Getenv("xpubBit"), btcNetwork.Params)
	if err != nil {
		return fmt.Errorf("ошибка ключа Bitcoin-кошелька: %w", err)
	}
	btcMonitor, err := bitcoinmonitor.New(bitcoinmonitor.Config{
		BaseURL:               btcAPIURL,
		HTTPClient:            &http.Client{Timeout: 15 * time.Second},
		RequiredConfirmations: btcConfirmations,
	})
	if err != nil {
		return fmt.Errorf("ошибка создания Bitcoin-монитора: %w", err)
	}

	ethNetworks, ethNetworkOptions, err := loadEthereumNetworks()
	if err != nil {
		return err
	}
	ethXPub := strings.TrimSpace(os.Getenv("xpubEth"))
	if ethXPub == "" {
		ethXPub = strings.TrimSpace(os.Getenv("XPUB_ETH"))
	}
	ethWallet, err := cryptowallet.NewETHWallet(ethXPub)
	if err != nil {
		return fmt.Errorf("ошибка ключа Ethereum-кошелька: %w", err)
	}
	ethMonitor, err := ethereummonitor.New(data.Config{
		Networks:                ethNetworks,
		HTTPClient:              &http.Client{Timeout: 20 * time.Second},
		RequiredConfirmations:   ethConfirmationsDefault(),
		MaxBlocksPerScan:        100,
		MaxAddressesPerLogQuery: 100,
		ReorgWindow:             64,
		RPCRetries:              2,
		RetryBaseDelay:          250 * time.Millisecond,
	})
	if err != nil {
		return fmt.Errorf("ошибка создания Ethereum-монитора: %w", err)
	}

	db, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("ошибка подключения к базе данных: %w", err)
	}
	defer db.Close()

	// Restore every EVM network checkpoint before the first scan. Checkpoints
	// for networks removed from ETH_NETWORKS are left untouched in the DB.
	configuredEVM := make(map[string]struct{}, len(ethNetworks))
	for _, network := range ethNetworks {
		configuredEVM[strings.ToLower(network.Name)] = struct{}{}
	}
	checkpoints, err := db.LoadNetworkCheckpoints(ctx)
	if err != nil {
		return fmt.Errorf("ошибка загрузки checkpoint EVM: %w", err)
	}
	for _, checkpoint := range checkpoints {
		if _, ok := configuredEVM[strings.ToLower(checkpoint.Network)]; !ok {
			log.Printf("Checkpoint сети %s пропущен: сеть отсутствует в ETH_NETWORKS", checkpoint.Network)
			continue
		}
		if err := ethMonitor.RestoreCheckpoint(checkpoint); err != nil {
			return fmt.Errorf("восстановление checkpoint сети %s: %w", checkpoint.Network, err)
		}
	}

	purchaseNetworks, err := loadPurchaseNetworks(btcNetwork.Name, ethNetworks)
	if err != nil {
		return err
	}
	purchaseAssets, err := loadPurchaseAssets()
	if err != nil {
		return err
	}

	derivers := map[string]eventsearch.AddressDeriver{
		strings.ToLower(btcNetwork.Name): btcWallet.BTCAddress,
	}
	for _, network := range ethNetworks {
		derivers[strings.ToLower(network.Name)] = ethWallet.ETHAddress
	}
	handler := eventsearch.NewMultiEventHandler(derivers)
	networks := []eventsearch.NetworkOptions{{
		Name: btcNetwork.Name,
		Kind: eventsearch.NetworkBitcoin,
	}}
	networks = append(networks, ethNetworkOptions...)

	if err := handler.Start(ctx, db, eventsearch.Monitors{
		Bitcoin:  btcMonitor,
		Ethereum: ethMonitor,
	}, eventsearch.Options{
		Networks:       networks,
		DefaultNetwork: btcNetwork.Name,
		MaxOpenOrders:  maxOpen,
		OrderTTL:       ttl,
		ScanInterval:   interval,
	}); err != nil {
		return err
	}

	log.Printf("Bitcoin: сеть %s, подтверждений %d", btcNetwork.Name, btcConfirmations)
	for _, network := range ethNetworks {
		log.Printf("EVM: сеть %s, chain ID %d, RPC endpoints %d, подтверждений %d",
			network.Name, network.ChainID, len(network.RPCURLs), network.RequiredConfirmations)
	}
	log.Printf("Проверка заказов раз в %s, срок заказа %s", interval, ttl)

	addr := strings.TrimSpace(os.Getenv("GRPC_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:5003"
	}
	// Network — сеть по умолчанию для старых клиентов. Клиенты, создающие
	// Ethereum/EVM-заказы, должны передавать в заказ точное имя EVM-сети.
	err = servFunc.Start(ctx, servFunc.Config{
		Addr:             addr,
		Token:            os.Getenv("GRPC_TOKEN"),
		TLSCert:          os.Getenv("GRPC_TLS_CERT"),
		TLSKey:           os.Getenv("GRPC_TLS_KEY"),
		Network:          btcNetwork.Name,
		EthereumNetwork:  ethNetworks[0].Name,
		PurchaseNetworks: purchaseNetworks,
		PurchaseAssets:   purchaseAssets,
	}, handler)
	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("ошибка gRPC сервера: %w", err)
	}
	return nil
}

// PURCHASE_NETWORKS is an optional JSON object mapping purchase names to
// exact database network names, for example {"Подписка.ETH":"arbitrum-one"}.
// Unmapped BTC products use BTC_NETWORK; other products use the first entry
// in ETH_NETWORKS.
func loadPurchaseNetworks(bitcoinNetwork string, ethereumNetworks []data.NetworkConfig) (map[string]string, error) {
	raw := strings.TrimSpace(os.Getenv("PURCHASE_NETWORKS"))
	if raw == "" {
		return nil, nil
	}
	var mappings map[string]string
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil {
		return nil, fmt.Errorf("PURCHASE_NETWORKS: неверный JSON: %w", err)
	}
	allowed := map[string]struct{}{strings.ToLower(bitcoinNetwork): {}}
	for _, network := range ethereumNetworks {
		allowed[strings.ToLower(network.Name)] = struct{}{}
	}
	clean := make(map[string]string, len(mappings))
	for purchase, network := range mappings {
		purchase = strings.TrimSpace(purchase)
		network = strings.TrimSpace(network)
		if purchase == "" || network == "" {
			return nil, fmt.Errorf("PURCHASE_NETWORKS: ключи и имена сетей не должны быть пустыми")
		}
		if _, ok := allowed[strings.ToLower(network)]; !ok {
			return nil, fmt.Errorf("PURCHASE_NETWORKS: сеть %q для покупки %q не входит в BTC_NETWORK или ETH_NETWORKS", network, purchase)
		}
		clean[purchase] = network
	}
	return clean, nil
}

// PURCHASE_ASSETS optionally overrides the asset associated with a purchase.
// This is useful for EVM networks whose native currency is not ETH, e.g. MATIC.
func loadPurchaseAssets() (map[string]string, error) {
	raw := strings.TrimSpace(os.Getenv("PURCHASE_ASSETS"))
	if raw == "" {
		return nil, nil
	}
	var assets map[string]string
	if err := json.Unmarshal([]byte(raw), &assets); err != nil {
		return nil, fmt.Errorf("PURCHASE_ASSETS: неверный JSON: %w", err)
	}
	clean := make(map[string]string, len(assets))
	for purchase, asset := range assets {
		purchase = strings.TrimSpace(purchase)
		asset = strings.TrimSpace(asset)
		if purchase == "" || asset == "" {
			return nil, fmt.Errorf("PURCHASE_ASSETS: названия покупок и активы не должны быть пустыми")
		}
		clean[purchase] = asset
	}
	return clean, nil
}

func loadEthereumNetworks() ([]data.NetworkConfig, []eventsearch.NetworkOptions, error) {
	names := splitList(os.Getenv("ETH_NETWORKS"))
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("ETH_NETWORKS не задан: укажите список EVM-сетей, например ethereum-mainnet,polygon-mainnet")
	}
	globalConfirmations, err := envInt("ETH_CONFIRMATIONS", 12)
	if err != nil {
		return nil, nil, err
	}

	networks := make([]data.NetworkConfig, 0, len(names))
	options := make([]eventsearch.NetworkOptions, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return nil, nil, fmt.Errorf("ETH_NETWORKS: сеть %q указана несколько раз", name)
		}
		seen[key] = struct{}{}
		envPrefix := "ETH_" + envSlug(name) + "_"

		chainIDText := strings.TrimSpace(os.Getenv(envPrefix + "CHAIN_ID"))
		if chainIDText == "" {
			return nil, nil, fmt.Errorf("%sCHAIN_ID не задан", envPrefix)
		}
		chainID, err := strconv.ParseUint(chainIDText, 10, 64)
		if err != nil || chainID == 0 {
			return nil, nil, fmt.Errorf("%sCHAIN_ID: требуется положительное число", envPrefix)
		}

		rpcURLs := splitList(os.Getenv(envPrefix + "RPC_URLS"))
		if len(rpcURLs) == 0 {
			if single := strings.TrimSpace(os.Getenv(envPrefix + "RPC_URL")); single != "" {
				rpcURLs = []string{single}
			}
		}
		if len(rpcURLs) == 0 {
			return nil, nil, fmt.Errorf("%sRPC_URL или %sRPC_URLS не заданы", envPrefix, envPrefix)
		}

		network := data.NetworkConfig{
			Name:                   name,
			ChainID:                chainID,
			RPCURLs:                rpcURLs,
			NativeSymbol:           envOr(envPrefix+"NATIVE_SYMBOL", "ETH"),
			RequiredConfirmations:  globalConfirmations,
			FinalityTag:            strings.TrimSpace(os.Getenv(envPrefix + "FINALITY_TAG")),
			TraceInternalTransfers: envBool(envPrefix + "TRACE_INTERNAL_TRANSFERS"),
		}
		if raw, ok := os.LookupEnv(envPrefix + "START_BLOCK"); ok {
			start, parseErr := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
			if parseErr != nil {
				return nil, nil, fmt.Errorf("%sSTART_BLOCK: требуется неотрицательное число", envPrefix)
			}
			network.StartBlock = start
			network.StartBlockSet = true
		}
		if raw := strings.TrimSpace(os.Getenv(envPrefix + "CONFIRMATIONS")); raw != "" {
			confirmations, parseErr := strconv.ParseInt(raw, 10, 64)
			if parseErr != nil || confirmations < 1 {
				return nil, nil, fmt.Errorf("%sCONFIRMATIONS: требуется число не меньше 1", envPrefix)
			}
			network.RequiredConfirmations = confirmations
		}
		if raw := strings.TrimSpace(os.Getenv(envPrefix + "TOKENS")); raw != "" {
			if err := json.Unmarshal([]byte(raw), &network.Tokens); err != nil {
				return nil, nil, fmt.Errorf("%sTOKENS: неверный JSON: %w", envPrefix, err)
			}
		}

		tokenAddresses := make(map[string]string, len(network.Tokens))
		for _, token := range network.Tokens {
			if strings.TrimSpace(token.Symbol) != "" && strings.TrimSpace(token.Address) != "" {
				tokenAddresses[strings.ToLower(token.Symbol)] = token.Address
			}
		}
		options = append(options, eventsearch.NetworkOptions{
			Name:           network.Name,
			Kind:           eventsearch.NetworkEthereum,
			NativeSymbol:   network.NativeSymbol,
			TokenAddresses: tokenAddresses,
		})
		networks = append(networks, network)
	}
	return networks, options, nil
}

func envSlug(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	name = strings.NewReplacer("-", "_", " ", "_").Replace(name)
	return name
}

func splitList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func envInt(name string, def int64) (int64, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s: нужно целое число не меньше 1", name)
	}
	return n, nil
}

func envDuration(name string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Second {
		return 0, fmt.Errorf("%s: нужна длительность вида 30s, 5m, 24h (не меньше 1s)", name)
	}
	return d, nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envBool(name string) bool {
	value := strings.TrimSpace(os.Getenv(name))
	parsed, err := strconv.ParseBool(value)
	return err == nil && parsed
}

func ethConfirmationsDefault() int64 {
	confirmations, err := envInt("ETH_CONFIRMATIONS", 12)
	if err != nil {
		return 12 // loadEthereumNetworks already reports this setting's parse error.
	}
	return confirmations
}
