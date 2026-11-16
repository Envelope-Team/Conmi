package main

import ( 
    "fmt"
    "context"
    "log"
    "net"
    "time"
    "os"
    "Server/database"
    api "Server/api"
    "Server/cryptowallet"
    "google.golang.org/grpc"
    "github.com/joho/godotenv"
    //"google.golang.org/grpc/codes"
    //"google.golang.org/grpc/status"
)

var db *database.Store

type userServer struct{
    api.UnimplementedCryptoServiceServer
}

func (s *userServer)CryptoBuy(ctx context.Context,req *api.CryptoBuyRequest)(*api.CryptoCheque,error){
    log.Printf("Получен запрос GetUser, ID: %d", req.GetName)
    log.Printf("Получен запрос на цену, ID: %d", req.Purchase)
    Addr:=cryptowallet.GetAddr()
    Cheque:=&api.CryptoCheque{
        AccNumber: Addr,
        Price: 5,
    }
    order:=database.Order{
        OrderID: "1",
        UserID: "Еблан",
        Network: "bitcoin-mainnet",
        Asset: "BTC",
        Address: Addr,
        ExpectedAmountAtomic: "100000",
    }

    err:=db.CreateOrder(ctx,order)
    if err !=nil{
        return Cheque,err
    }
    return Cheque,nil
}

func InitDB()(*database.Store,error){
    ctx,cancel:= context.WithTimeout(
       context.Background(),
       30*time.Second,
    )
    defer cancel()

    err:=database.CreateDatabase(ctx,os.Getenv("PG_ADMIN_DSN"),"crypto_payments")
    if err !=nil{
       return nil,err
    }
    
    db,err:=database.Open(ctx,os.Getenv("DATABASE_URL"))
    if err !=nil{
       return nil,err
    }

    err = db.Migrate(ctx);if err !=nil{
       fmt.Println("Таблица уже существует")
       return db,nil
    }
    return db,nil
}



func main(){
    err := godotenv.Load("sql.env")
    if err != nil {
        log.Fatal("Cannot load .env file:", err)
    }
    fmt.Println("Начало")
    db,err =InitDB()
    if err !=nil{
       log.Fatal("Ошибка:",err)
    }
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
