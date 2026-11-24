package main

import ( 
    "fmt"
    "context"
    "log"
    "Server/database"
    "Server/servFunc"
    "Server/eventsearch"
    "github.com/joho/godotenv"
    //"google.golang.org/grpc/codes"
    //"google.golang.org/grpc/status"
)

func main(){
//Чтение env файла    
    err := godotenv.Load("data.env")
    if err != nil {
        log.Fatal("Cannot load .env file:", err)
    }
    fmt.Println("Начало")
//Инициализация базы данных
    db,err:=database.InitDB()
    if err !=nil{
        log.Println("Ошибка инициализации базы данных:",err)
    }
//Создание контексте и запуск обработчика событий
    ctx:=context.Background()
    EventHandler:=eventsearch.NewEventHandler()
    EventHandler.Start(ctx,db)
//Запуск gRPC сервера
err = servFunc.Start(EventHandler)
if err !=nil{
    return
}
}
