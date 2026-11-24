// Тестовый клиент gRPC-сервера.
//
// Раньше этот файл лежал в корне рядом с main.go. В одном пакете main было
// две функции main, и проект не собирался: "main redeclared in this block".
// Теперь клиент — отдельная программа:
//
//	GRPC_TOKEN=... go run ./cmd/client
package main

import (
	"context"
	"log"
	"os"
	"time"

	api "Server/api"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

func main() {
	addr := os.Getenv("GRPC_ADDR")
	if addr == "" {
		addr = "127.0.0.1:5003"
	}
	// Без TLS подключаемся только к локальному серверу. Для удалённого
	// сервера нужны credentials.NewClientTLSFromFile или системные сертификаты.
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Ошибка подключения: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Сервер требует токен в заголовке authorization.
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+os.Getenv("GRPC_TOKEN"))

	response, err := api.NewCryptoServiceClient(conn).CryptoBuy(ctx, &api.CryptoBuyRequest{
		Purchase: "Подписка",
		Name:     "test-user",
	})
	if err != nil {
		log.Fatalf("Ошибка запроса: %v", err)
	}
	log.Printf("Адрес: %s, сумма: %d сатоши", response.GetAccNumber(), response.GetPrice())
}
