package servFunc

import (
	"context"
	"net"
	"log"
	"Server/cryptowallet"
	"Server/database"
	api "Server/api"
	"Server/eventsearch"
	"google.golang.org/grpc"
)

    type userServer struct{
       api.UnimplementedCryptoServiceServer
	   eventHandler *eventsearch.EventHandler
    }
//Наша gRPC функция(Получает запрос от клиента,выдает ему чек и посылает новое событие в обработчик)
func (s *userServer)CryptoBuy(ctx context.Context,req *api.CryptoBuyRequest)(*api.CryptoCheque,error){
    log.Printf("Получен запрос GetUser, ID: %d", req.GetName)
    log.Printf("Получен запрос на цену, ID: %d", req.Purchase)
    Addr:=cryptowallet.GetAddr()
    Cheque:=&api.CryptoCheque{
        AccNumber: Addr,
        Price: 5,
    }
	name:=req.GetName()
    order:=database.Order{
        OrderID: "2",
        UserID: name,
        Network: "bitcoin-mainnet",
        Asset: "BTC",
        Address: Addr,
        ExpectedAmountAtomic: "100000",
    }
	event:=eventsearch.Event{
		Type:eventsearch.EventNewOrder,
		UserID:name,
        Data: order,
	}
    s.eventHandler.Publush(event)

    return Cheque,nil
}
//Запуск gRPC сервера(требует ссылку на обработчик событий)
func Start(e *eventsearch.EventHandler)error{

	lis, err:=net.Listen("tcp", ":5003")
    if err !=nil{
        log.Printf("Ошибка прослушивания порта:",err)
		return err
    }

    grpcServer:= grpc.NewServer()
    api.RegisterCryptoServiceServer(
        grpcServer,
        &userServer{
			eventHandler: e,
		},
    )

    if err :=grpcServer.Serve(lis);err !=nil{
        log.Printf("Ошибка создания сервера:",err)
		return err
    }
	return nil
}