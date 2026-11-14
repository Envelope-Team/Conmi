package main

import (
	"context"
    "log"
    "time"

    api "example.com/grpc-demo/api"

    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main(){
	conn,err := grpc.NewClient(
		"localhost:5003",
		grpc.WithTransportCredentials(
			insecure.NewCredentials(),
		),
	)
	if err != nil{
		log.Printf("Ошибка подключения:",err)
	}
	defer conn.Close()

	client:=api.NewCryptoServiceClient(conn)
	ctx,cancel:=context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	response,err:=client.CryptoBuy(
		ctx,
		&api.CryptoBuyRequest {
			Purchase: "Подписка",
			Name: "Еблан",
		},
	)
	if err != nil {
        log.Fatalf("Ошибка запроса: %v", err)
    }
	log.Printf(response.GetAccNumber())
	log.Printf("Цена:",response.GetPrice())
}