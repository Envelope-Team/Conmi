package eventsearch

import (
    "fmt"
    "context"
    "log"
    "Server/database"
)

type EventType string

const (
    EventNewOrder EventType ="NewOrder"
    EventNewEdit EventType ="NewEdit"
)

type Event struct{
    Type EventType
    UserID string
    Data any
}

type EventHandler struct{
    events chan Event
}
//Создание нового обработчика
func NewEventHandler()*EventHandler{
    return &EventHandler{
       events:make(chan Event,100),
    }
}
//Добавление нового события
func (e *EventHandler)Publush(event Event){
     e.events<-event
}
//Запуск нового обработчика
func (e *EventHandler)Start(ctx context.Context,db *database.Store){
     go func(){
           for{
               select{
               case<-ctx.Done():
                  return
               case event:= <-e.events:
                  handlerEvent(event,db,ctx)
               }
           }
     }()
}
//Обработка событий
func handlerEvent(event Event,db *database.Store,ctx context.Context){
     switch event.Type{
     case EventNewOrder:
              order, ok := event.Data.(database.Order)
              if !ok {
    // Обработка ошибки: в event.Data пришел неожиданный тип
                 fmt.Errorf("invalid event data type: expected database.Order, got %T", event.Data)
                 return 
              }
              err:=db.CreateOrder(ctx, order)
              if err !=nil{
                log.Println("Ошибка создания нового ордера:",err)
              }
     }
}
