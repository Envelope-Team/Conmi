package eventsearch

import (
    //"fmt"
	"context"
	"errors"
	"log"
	"time"
	"sync"

	"Server/database"
	"Server/logging"
	"Server/cryptowallet/bitcoinmonitor"
)

type EventType string

const (
	EventNewOrder EventType = "NewOrder"
	EventNewEdit  EventType = "NewEdit"
	//EventCheckOrder EventType = "CheckOrder"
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

var q *Queue
var prevLines int

type Queue struct {
    mu    sync.Mutex
    cond  *sync.Cond
    Orders []bitcoinmonitor.WatchedAddress
}

func NewQueue() *Queue {
    q := &Queue{}
    q.cond = sync.NewCond(&q.mu)
    return q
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
func (e *EventHandler) Start(ctx context.Context, db *database.Store,m *bitcoinmonitor.Monitor) {
    q = NewQueue()
    prevLines = 0
    go verification(m,ctx)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event,ok := <-e.events:
				if !ok {
                    return
                }
				e.handle(ctx, db, event)
			}
		}
	}()
}

func (e *EventHandler) handle(ctx context.Context, db *database.Store, event Event) {
	var result Result
	//var orders []bitcoinmonitor.WatchedAddress
	
//переместить верификацию из обработчика
	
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
            str:="Ошибка создания заказа %s: %v"+ order.OrderID
			logging.WriteLog(err,str)
		}
		result = Result{Order: created, Err: err}
	    addrs:=bitcoinmonitor.WatchedAddress{
			Address: created.Address,
			OrderID: created.OrderID,
		}
        q.mu.Lock()
		q.Orders= append(q.Orders,addrs)
        q.cond.Signal()
        q.mu.Unlock()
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
//Функция постоянной проверки адресов
//В горутине обновщяет историю ордеров раз в 5 секунд
func verification(m *bitcoinmonitor.Monitor,ctx context.Context){
        q.mu.Lock()

        // Ждём, пока появятся заказы
        for len(q.Orders) == 0 {
            q.cond.Wait()
        }
		q.mu.Unlock()
//запускаем цикл,проверяющий заказы раз в 5 секунд и выводящий логи в терминал
	    ticker := time.NewTicker(5 * time.Second)
	    defer ticker.Stop()
	    for range ticker.C{
            Payment,err:=m.Scan(ctx,q.Orders)
			if err !=nil{
                logging.WriteLog(err,"Ошибка скана платежей:")
//Убрал return,потому что при временом отключении интернета сервер уже никогда проверять платежи не будет
			}
            
            prevLines=logging.WriteScanLog(Payment,&q.Orders,prevLines)
		}
}
