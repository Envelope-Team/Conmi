package main

import (
	"fmt"
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"net/http"
	"time"

	"Server/cryptowallet"
	"Server/cryptowallet/bitcoinmonitor"
	"Server/database"
	"Server/eventsearch"
	"Server/servFunc"
    "Server/logging"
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

	// data.env необязателен. Раньше его отсутствие завершало программу, и
	// секреты приходилось держать в файле рядом с кодом (так они и попали в git).
	// Теперь переменные можно задать окружением (systemd, Docker secrets), а
	// файл, если он есть, только дополняет их. Уже заданные переменные он не перезаписывает.
	if _, err := os.Stat("data.env"); err == nil {
		if err := godotenv.Load("data.env"); err != nil {
			log.Fatalf("Ошибка чтения data.env: %v", err)
		}
	}
    _,err:=logging.CreateLogFile()
	if err !=nil{
		fmt.Println(err)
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
	cnf:=bitcoinmonitor.Config{
        BaseURL: bitcoinmonitor.TestnetURL,

        HTTPClient: &http.Client{
            Timeout: 15 * time.Second,
        },

        RequiredConfirmations: 2,
    }
    monitor,err:=bitcoinmonitor.New(cnf)
	if err !=nil{
		log.Fatalf("Ошибка создания монитора: %v", err)
	}
	// Раньше ошибка подключения к базе только печаталась, и сервер запускался
	// с db == nil: первый же заказ ронял процесс (nil pointer). Теперь без
	// базы сервер не стартует.
	db, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Ошибка подключения к базе данных: %v", err)
	}
	defer db.Close()

	// xpub проверяется при старте: это должен быть публичный ключ основной
	// сети, а не xprv. Подробнее в cryptowallet.NewBTCWallet.
	wallet, err := cryptowallet.NewBTCWallet(os.Getenv("xpubBit"))
	if err != nil {
		log.Fatalf("Ошибка ключа кошелька: %v", err)
	}

	handler := eventsearch.NewEventHandler(wallet.BTCAddress)
	handler.Start(ctx, db,monitor)

	addr := os.Getenv("GRPC_ADDR")
	if addr == "" {
		addr = "127.0.0.1:5003"
	}
	cfg := servFunc.Config{
		Addr:    addr,
		Token:   os.Getenv("GRPC_TOKEN"),
		TLSCert: os.Getenv("GRPC_TLS_CERT"),
		TLSKey:  os.Getenv("GRPC_TLS_KEY"),
	}
	if err := servFunc.Start(ctx, cfg, handler); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("Ошибка gRPC сервера: %v", err)
	}
}
