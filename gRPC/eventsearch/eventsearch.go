package eventsearch

import (
	"context"
	"errors"
	"log"

	"Server/database"
)

type EventType string

const (
	EventNewOrder EventType = "NewOrder"
	EventNewEdit  EventType = "NewEdit"
)

// Result — ответ обработчика на событие.
type Result struct {
	Order database.Order
	Err   error
}

// Event — событие для обработчика.
//
// Reply — канал, в который обработчик вернёт результат. Раньше событие
// отправлялось «вслепую»: gRPC-метод возвращал клиенту чек сразу, не дожидаясь
// записи заказа. Если запись падала (а с захардкоженным OrderID "2" так
// случалось на каждом заказе после первого), клиент платил по заказу, которого
// нет в базе. Теперь вызывающий ждёт ответа и выдаёт чек только после успешной записи.
type Event struct {
	Type   EventType
	UserID string
	Data   any
	Reply  chan<- Result
}

// ErrBusy — очередь событий заполнена.
var ErrBusy = errors.New("event queue is full")

type EventHandler struct {
	events chan Event
	derive func(index uint32) (string, error)
}

// NewEventHandler создаёт обработчик. derive выводит адрес оплаты по индексу
// (cryptowallet.Wallet.BTCAddress).
func NewEventHandler(derive func(index uint32) (string, error)) *EventHandler {
	return &EventHandler{
		events: make(chan Event, 100),
		derive: derive,
	}
}

// Publish ставит событие в очередь.
//
// Раньше метод назывался Publush и при полной очереди (100 событий)
// блокировался навсегда. Медленная база или поток запросов вешали все
// gRPC-вызовы, а заодно горутины и память сервера. Теперь при полной очереди
// сразу возвращается ErrBusy (клиент получит Unavailable и повторит запрос
// позже), а при отмене запроса — ctx.Err().
func (e *EventHandler) Publish(ctx context.Context, event Event) error {
	select {
	case e.events <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrBusy
	}
}

// Start запускает обработчик событий. Он останавливается при отмене ctx.
func (e *EventHandler) Start(ctx context.Context, db *database.Store) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-e.events:
				e.handle(ctx, db, event)
			}
		}
	}()
}

func (e *EventHandler) handle(ctx context.Context, db *database.Store, event Event) {
	var result Result
	switch event.Type {
	case EventNewOrder:
		order, ok := event.Data.(database.Order)
		if !ok {
			// Раньше здесь вызывался fmt.Errorf, результат которого никуда не
			// попадал (go vet: "result of fmt.Errorf call not used"), и ошибка
			// терялась бесследно.
			result.Err = errors.New("invalid event data type")
			log.Printf("NewOrder: неожиданный тип данных %T", event.Data)
			break
		}
		created, err := db.CreateOrderWithAddress(ctx, order, e.derive)
		if err != nil {
			log.Printf("Ошибка создания заказа %s: %v", order.OrderID, err)
		}
		result = Result{Order: created, Err: err}
	default:
		result.Err = errors.New("unknown event type")
	}
	if event.Reply != nil {
		// Reply создаётся с буфером 1, поэтому отправка не блокирует
		// обработчик, даже если вызывающий уже не ждёт (истёк таймаут).
		select {
		case event.Reply <- result:
		default:
		}
	}
}
