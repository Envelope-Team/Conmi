package main

import ( 
    "fmt"
    "context"
    "log"
    "net"

    api "Server/api"
    "Server/cryptowallet"
    "google.golang.org/grpc"
    //"google.golang.org/grpc/codes"
    //"google.golang.org/grpc/status"
)

type userServer struct{
    api.UnimplementedCryptoServiceServer
}

func (s *userServer)CryptoBuy(ctx context.Context,req *api.CryptoBuyRequest)(*api.CryptoCheque,error){
    log.Printf("Получен запрос GetUser, ID: %d", req.GetName)
    log.Printf("Получен запрос на цену, ID: %d", req.Purchase)
    Addr:=cryptowallet.GetAddr()
    return &api.CryptoCheque{
        AccNumber: Addr,
        Price: 5,
    },nil
}

func main(){
    fmt.Println("Начало")
    lis, err:=net.Listen("tcp", ":5003")
    if err !=nil{
        log.Printf("Ошибка прослушивания порта:",err)
    }

    grpcServer:= grpc.NewServer()
    api.RegisterCryptoServiceServer(
        grpcServer,
        &userServer{},
    )

    if err :=grpcServer.Serve(lis);err !=nil{
        log.Printf("Ошибка создания сервера:",err)
    }
}
