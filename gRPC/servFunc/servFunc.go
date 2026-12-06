package servFunc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	api "Server/api"
	"Server/database"
	"Server/eventsearch"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Config — настройки gRPC-сервера (заполняются из переменных окружения в main).
type Config struct {
	// Адрес прослушивания. Раньше сервер слушал ":5003", то есть ВСЕ сетевые
	// интерфейсы: любой, кто достучится до порта, мог создавать заказы.
	// По умолчанию теперь только 127.0.0.1:5003.
	Addr string
	// Общий секрет для клиентов (заголовок authorization: Bearer <токен>).
	// Раньше авторизации не было вовсе.
	Token string
	// Сертификат и ключ TLS. Раньше соединение шло открытым текстом. Без TLS
	// сервер теперь соглашается слушать только loopback.
	TLSCert, TLSKey string
	// Сеть заказов (cryptowallet.Network.Name), например "bitcoin-mainnet".
	Network string
}

// Каталог товаров. Цена определяется ТОЛЬКО на сервере.
// Раньше поле purchase из запроса игнорировалось, клиенту всегда сообщалась
// цена 5, а в заказ записывалось 100000 сатоши: клиент видел одну сумму, а
// система ждала другую. Теперь неизвестный товар отклоняется, а в ответе та же
// сумма, что и в заказе, в сатоши.
// Сеть заказа задаётся конфигурацией сервера (BTC_NETWORK), а не каталогом.
type product struct {
	Asset        string
	AmountAtomic int64 // сумма в минимальных единицах (сатоши)
}

var catalog = map[string]product{
	"Подписка": {Asset: "BTC", AmountAtomic: 2000},
}

type userServer struct {
	api.UnimplementedCryptoServiceServer
	eventHandler *eventsearch.EventHandler
	network      string
}

// Проверка идентификатора пользователя: 1–128 символов UTF-8 без управляющих
// символов. Раньше принималось что угодно, включая пустую строку и мегабайтные
// строки с переводами строк, которые попадали в базу и в логи.
func validUserID(s string) bool {
	if s == "" || len(s) > 512 || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 128 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Случайный идентификатор заказа (128 бит из криптостойкого генератора).
// Раньше OrderID был захардкожен как "2": второй и последующие заказы падали
// на конфликте первичного ключа, но клиент всё равно получал реквизиты оплаты.
func newOrderID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CryptoBuy создаёт заказ и возвращает адрес и сумму для оплаты.
func (s *userServer) CryptoBuy(ctx context.Context, req *api.CryptoBuyRequest) (*api.CryptoCheque, error) {
	item, ok := catalog[req.GetPurchase()]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "unknown purchase")
	}
	userID := req.GetName()
	if !validUserID(userID) {
		return nil, status.Error(codes.InvalidArgument, "invalid name")
	}
	orderID, err := newOrderID()
	if err != nil {
		log.Printf("CryptoBuy: генерация ID заказа: %v", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	// Буфер 1: обработчик не заблокируется, даже если клиент уже ушёл.
	reply := make(chan eventsearch.Result, 1)
	event := eventsearch.Event{
		Type:   eventsearch.EventNewOrder,
		UserID: userID,
		Data: database.Order{
			OrderID:              orderID,
			UserID:               userID,
			Network:              s.network,
			Asset:                item.Asset,
			ExpectedAmountAtomic: fmt.Sprint(item.AmountAtomic),
		},
		Reply: reply,
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.eventHandler.Publish(ctx, event); err != nil {
		if errors.Is(err, eventsearch.ErrBusy) {
			return nil, status.Error(codes.Unavailable, "server busy, retry later")
		}
		return nil, status.FromContextError(err).Err()
	}
	// Чек отдаём только после того, как заказ действительно сохранён в базе.
	select {
	case res := <-reply:
		if errors.Is(res.Err, eventsearch.ErrTooManyOrders) {
			return nil, status.Error(codes.ResourceExhausted, "too many open orders, retry later")
		}
		if res.Err != nil {
			// Подробности ошибки (SQL, адреса) клиенту не раскрываем, они в логе сервера.
			return nil, status.Error(codes.Internal, "order was not created")
		}
		// В лог пишем только ID заказа, без имени пользователя (персональные данные).
		log.Printf("CryptoBuy: выдан заказ %s", res.Order.OrderID)
		return &api.CryptoCheque{AccNumber: res.Order.Address, Price: item.AmountAtomic}, nil
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	}
}

// authInterceptor пропускает только запросы с верным токеном.
// Сравнение за постоянное время: по времени ответа нельзя подобрать токен посимвольно.
func authInterceptor(token string) grpc.UnaryServerInterceptor {
	expected := []byte("Bearer " + token)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get("authorization")
		if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), expected) != 1 {
			return nil, status.Error(codes.Unauthenticated, "unauthenticated")
		}
		return handler(ctx, req)
	}
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Start запускает gRPC-сервер и останавливает его при отмене ctx.
func Start(ctx context.Context, cfg Config, e *eventsearch.EventHandler) error {
	if len(cfg.Token) < 32 {
		return errors.New("GRPC_TOKEN должен быть не короче 32 символов")
	}
	if cfg.Network == "" {
		return errors.New("сеть заказов не задана")
	}
	useTLS := cfg.TLSCert != "" || cfg.TLSKey != ""
	if !useTLS && !isLoopback(cfg.Addr) {
		return fmt.Errorf("адрес %s доступен из сети: задайте GRPC_TLS_CERT и GRPC_TLS_KEY или слушайте 127.0.0.1", cfg.Addr)
	}
	opts := []grpc.ServerOption{
		grpc.UnaryInterceptor(authInterceptor(cfg.Token)),
		// Запрос CryptoBuy занимает сотни байт. Лимит 16 КиБ вместо стандартных
		// 4 МиБ не даёт тратить память сервера огромными сообщениями.
		grpc.MaxRecvMsgSize(16 << 10),
		grpc.ConnectionTimeout(10 * time.Second),
	}
	if useTLS {
		creds, err := credentials.NewServerTLSFromFile(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return fmt.Errorf("TLS: %w", err)
		}
		opts = append(opts, grpc.Creds(creds))
	}
	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("прослушивание %s: %w", cfg.Addr, err)
	}
	grpcServer := grpc.NewServer(opts...)
	api.RegisterCryptoServiceServer(grpcServer, &userServer{eventHandler: e, network: cfg.Network})
	// Корректная остановка по сигналу: дожидаемся завершения текущих запросов.
	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()
	log.Printf("gRPC сервер слушает %s (TLS: %v)", cfg.Addr, useTLS)
	return grpcServer.Serve(lis)
}
