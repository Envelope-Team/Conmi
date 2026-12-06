package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"Server/cryptowallet"
	"Server/cryptowallet/bitcoinmonitor"
	"Server/database"
	"Server/eventsearch"
	"Server/logging"
	"Server/servFunc"

	"github.com/joho/godotenv"
)

// Порядок запуска:
//
//	go run . -init-db   — один раз: создать базу crypto_payments (нужен PG_ADMIN_DSN)
//	go run .            — обычный запуск (нужны DATABASE_URL, xpubBit, GRPC_TOKEN)
//
// Все переменные описаны в data.env.example.
func main() {
	initDB := flag.Bool("init-db", false, "создать базу данных crypto_payments под учётной записью PG_ADMIN_DSN и выйти")
	flag.Parse()

	// data.env необязателен: переменные можно задать окружением (systemd,
	// Docker secrets). Уже заданные переменные файл не перезаписывает.
	if _, err := os.Stat("data.env"); err == nil {
		if err := godotenv.Load("data.env"); err != nil {
			log.Fatalf("Ошибка чтения data.env: %v", err)
		}
	}

	// Остановка по Ctrl+C или SIGTERM (docker stop, systemctl stop).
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

	network, err := cryptowallet.LookupNetwork(os.Getenv("BTC_NETWORK"))
	if err != nil {
		return err
	}
	confirmations, err := envInt("BTC_CONFIRMATIONS", 2)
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
	apiURL := os.Getenv("BTC_API_URL")
	if apiURL == "" {
		apiURL = network.EsploraURL
	}

	// Ключ проверяется при старте: только публичный и только для выбранной сети.
	wallet, err := cryptowallet.NewBTCWallet(os.Getenv("xpubBit"), network.Params)
	if err != nil {
		return fmt.Errorf("ошибка ключа кошелька: %w", err)
	}
	monitor, err := bitcoinmonitor.New(bitcoinmonitor.Config{
		BaseURL:               apiURL,
		HTTPClient:            &http.Client{Timeout: 15 * time.Second},
		RequiredConfirmations: confirmations,
	})
	if err != nil {
		return fmt.Errorf("ошибка создания монитора: %w", err)
	}
	// Без базы сервер не стартует.
	db, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("ошибка подключения к базе данных: %w", err)
	}
	defer db.Close()

	handler := eventsearch.NewEventHandler(wallet.BTCAddress)
	if err := handler.Start(ctx, db, monitor, eventsearch.Options{
		Network:       network.Name,
		MaxOpenOrders: maxOpen,
		OrderTTL:      ttl,
		ScanInterval:  interval,
	}); err != nil {
		return err
	}
	log.Printf("Сеть: %s, подтверждений: %d, проверка раз в %s, срок заказа %s", network.Name, confirmations, interval, ttl)

	addr := os.Getenv("GRPC_ADDR")
	if addr == "" {
		addr = "127.0.0.1:5003"
	}
	err = servFunc.Start(ctx, servFunc.Config{
		Addr:    addr,
		Token:   os.Getenv("GRPC_TOKEN"),
		TLSCert: os.Getenv("GRPC_TLS_CERT"),
		TLSKey:  os.Getenv("GRPC_TLS_KEY"),
		Network: network.Name,
	}, handler)
	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("ошибка gRPC сервера: %w", err)
	}
	return nil
}

func envInt(name string, def int64) (int64, error) {
	v := os.Getenv(name)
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
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Second {
		return 0, fmt.Errorf("%s: нужна длительность вида 30s, 5m, 24h (не меньше 1s)", name)
	}
	return d, nil
}
