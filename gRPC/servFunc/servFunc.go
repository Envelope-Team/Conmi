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

// Config contains the gRPC server and payment-network routing settings.
type Config struct {
	Addr    string
	Token   string
	TLSCert string
	TLSKey  string

	// Network is the Bitcoin/default network. Existing clients which only send
	// a purchase name continue to receive Bitcoin orders by default.
	Network string
	// EthereumNetwork is the default EVM network used by ETH-denominated
	// catalog products when PurchaseNetworks has no explicit mapping.
	EthereumNetwork string
	// PurchaseNetworks optionally maps the exact catalog purchase name to a
	// configured network name. This is how one product can select Arbitrum,
	// Base, Polygon, etc. without changing the protobuf request.
	PurchaseNetworks map[string]string
	// PurchaseAssets optionally overrides the asset recorded for a product.
	// For example, map an EVM-native product to MATIC on Polygon instead of ETH.
	PurchaseAssets map[string]string
}

type product struct {
	Asset        string
	AmountAtomic int64
}

var catalog = map[string]product{
	"Подписка.BTC": {Asset: "BTC", AmountAtomic: 2000},
	"Подписка.ETH": {Asset: "ETH", AmountAtomic: 2000},
}

type userServer struct {
	api.UnimplementedCryptoServiceServer
	eventHandler     *eventsearch.EventHandler
	bitcoinNetwork   string
	ethereumNetwork  string
	purchaseNetworks map[string]string
	purchaseAssets   map[string]string
}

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

func newOrderID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func normalizePurchaseName(name string) string {
	return strings.TrimSpace(name)
}

func (s *userServer) assetForPurchase(purchase string, item product) string {
	key := strings.ToLower(normalizePurchaseName(purchase))
	if asset := strings.TrimSpace(s.purchaseAssets[key]); asset != "" {
		return asset
	}
	return item.Asset
}

func (s *userServer) networkForPurchase(purchase, asset string) (string, error) {
	key := strings.ToLower(normalizePurchaseName(purchase))
	mappedNetwork := strings.TrimSpace(s.purchaseNetworks[key])
	if strings.EqualFold(asset, "BTC") {
		if s.bitcoinNetwork == "" {
			return "", errors.New("Bitcoin network is not configured")
		}
		if mappedNetwork != "" && !strings.EqualFold(mappedNetwork, s.bitcoinNetwork) {
			return "", fmt.Errorf("BTC-покупка %q не может быть направлена в EVM-сеть %q", purchase, mappedNetwork)
		}
		return s.bitcoinNetwork, nil
	}
	if mappedNetwork != "" {
		if strings.EqualFold(mappedNetwork, s.bitcoinNetwork) {
			return "", fmt.Errorf("EVM-покупка %q не может быть направлена в Bitcoin-сеть %q", purchase, mappedNetwork)
		}
		return mappedNetwork, nil
	}
	if s.ethereumNetwork == "" {
		return "", fmt.Errorf("для актива %s не задана EVM-сеть по умолчанию", asset)
	}
	return s.ethereumNetwork, nil
}

// CryptoBuy creates the order and returns its payment address and amount.
// The network comes from the server-side product routing table, never from an
// untrusted client-supplied network string.
func (s *userServer) CryptoBuy(ctx context.Context, req *api.CryptoBuyRequest) (*api.CryptoCheque, error) {
	purchase := normalizePurchaseName(req.GetPurchase())
	item, ok := catalog[purchase]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "unknown purchase")
	}
	userID := req.GetName()
	if !validUserID(userID) {
		return nil, status.Error(codes.InvalidArgument, "invalid name")
	}
	asset := s.assetForPurchase(purchase, item)
	network, err := s.networkForPurchase(purchase, asset)
	if err != nil {
		log.Printf("CryptoBuy: выбор сети для покупки %q: %v", purchase, err)
		return nil, status.Error(codes.FailedPrecondition, "payment network is not configured")
	}
	orderID, err := newOrderID()
	if err != nil {
		log.Printf("CryptoBuy: генерация ID заказа: %v", err)
		return nil, status.Error(codes.Internal, "internal error")
	}

	reply := make(chan eventsearch.Result, 1)
	event := eventsearch.Event{
		Type:   eventsearch.EventNewOrder,
		UserID: userID,
		Data: database.Order{
			OrderID:              orderID,
			UserID:               userID,
			Network:              network,
			Asset:                asset,
			ExpectedAmountAtomic: fmt.Sprint(item.AmountAtomic),
		},
		Reply: reply,
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.eventHandler.Publish(requestCtx, event); err != nil {
		if errors.Is(err, eventsearch.ErrBusy) {
			return nil, status.Error(codes.Unavailable, "server busy, retry later")
		}
		return nil, status.FromContextError(err).Err()
	}
	select {
	case result := <-reply:
		if errors.Is(result.Err, eventsearch.ErrTooManyOrders) {
			return nil, status.Error(codes.ResourceExhausted, "too many open orders, retry later")
		}
		if result.Err != nil {
			return nil, status.Error(codes.Internal, "order was not created")
		}
		log.Printf("CryptoBuy: выдан заказ %s для сети %s", result.Order.OrderID, result.Order.Network)
		return &api.CryptoCheque{AccNumber: result.Order.Address, Price: item.AmountAtomic}, nil
	case <-requestCtx.Done():
		return nil, status.FromContextError(requestCtx.Err()).Err()
	}
}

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

// Start starts the single gRPC server used by both Bitcoin and EVM orders.
func Start(ctx context.Context, cfg Config, handler *eventsearch.EventHandler) error {
	if len(cfg.Token) < 32 {
		return errors.New("GRPC_TOKEN должен быть не короче 32 символов")
	}
	if strings.TrimSpace(cfg.Network) == "" {
		return errors.New("Bitcoin/default network is not configured")
	}
	if handler == nil {
		return errors.New("event handler is nil")
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:5003"
	}
	useTLS := cfg.TLSCert != "" || cfg.TLSKey != ""
	if (cfg.TLSCert == "") != (cfg.TLSKey == "") {
		return errors.New("GRPC_TLS_CERT и GRPC_TLS_KEY должны задаваться вместе")
	}
	if !useTLS && !isLoopback(cfg.Addr) {
		return fmt.Errorf("адрес %s доступен из сети: задайте GRPC_TLS_CERT и GRPC_TLS_KEY или слушайте 127.0.0.1", cfg.Addr)
	}

	purchaseNetworks := make(map[string]string, len(cfg.PurchaseNetworks))
	for purchase, network := range cfg.PurchaseNetworks {
		purchaseNetworks[strings.ToLower(normalizePurchaseName(purchase))] = strings.TrimSpace(network)
	}
	purchaseAssets := make(map[string]string, len(cfg.PurchaseAssets))
	for purchase, asset := range cfg.PurchaseAssets {
		purchaseAssets[strings.ToLower(normalizePurchaseName(purchase))] = strings.TrimSpace(asset)
	}

	opts := []grpc.ServerOption{
		grpc.UnaryInterceptor(authInterceptor(cfg.Token)),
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
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("прослушивание %s: %w", cfg.Addr, err)
	}
	grpcServer := grpc.NewServer(opts...)
	api.RegisterCryptoServiceServer(grpcServer, &userServer{
		eventHandler:     handler,
		bitcoinNetwork:   cfg.Network,
		ethereumNetwork:  cfg.EthereumNetwork,
		purchaseNetworks: purchaseNetworks,
		purchaseAssets:   purchaseAssets,
	})
	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()
	log.Printf("gRPC сервер слушает %s (TLS: %v)", cfg.Addr, useTLS)
	return grpcServer.Serve(listener)
}
