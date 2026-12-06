package servFunc

import (
	"context"
	"strings"
	"testing"

	api "Server/api"
	"Server/eventsearch"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestValidUserID(t *testing.T) {
	for _, ok := range []string{"user-1", "Иван", "a@b.c"} {
		if !validUserID(ok) {
			t.Errorf("%q must be valid", ok)
		}
	}
	for _, bad := range []string{"", "a\nb", "a\x00b", strings.Repeat("я", 129), string([]byte{0xff})} {
		if validUserID(bad) {
			t.Errorf("%q must be invalid", bad)
		}
	}
}

func TestOrderIDsAreRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id, err := newOrderID()
		if err != nil || len(id) != 32 || seen[id] {
			t.Fatalf("bad order id %q", id)
		}
		seen[id] = true
	}
}

func TestAuthInterceptor(t *testing.T) {
	token := strings.Repeat("s", 40)
	intercept := authInterceptor(token)
	call := func(md metadata.MD) codes.Code {
		ctx := metadata.NewIncomingContext(context.Background(), md)
		_, err := intercept(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) { return "ok", nil })
		return status.Code(err)
	}
	if call(metadata.Pairs("authorization", "Bearer "+token)) != codes.OK {
		t.Fatal("valid token rejected")
	}
	for _, md := range []metadata.MD{nil, metadata.Pairs("authorization", "Bearer wrong"), metadata.Pairs("authorization", token)} {
		if call(md) != codes.Unauthenticated {
			t.Fatalf("invalid token accepted: %v", md)
		}
	}
}

func TestStartRefusesUnsafeConfig(t *testing.T) {
	h := eventsearch.NewEventHandler(nil)
	ctx := context.Background()
	if err := Start(ctx, Config{Addr: "127.0.0.1:0", Token: "short", Network: "bitcoin-mainnet"}, h); err == nil {
		t.Fatal("short token must be rejected")
	}
	if err := Start(ctx, Config{Addr: "0.0.0.0:0", Token: strings.Repeat("x", 32), Network: "bitcoin-mainnet"}, h); err == nil {
		t.Fatal("public address without TLS must be rejected")
	}
	if err := Start(ctx, Config{Addr: "127.0.0.1:0", Token: strings.Repeat("x", 32)}, h); err == nil {
		t.Fatal("missing network must be rejected")
	}
}

func TestUnknownPurchaseRejected(t *testing.T) {
	s := &userServer{eventHandler: eventsearch.NewEventHandler(nil)}
	_, err := s.CryptoBuy(context.Background(), &api.CryptoBuyRequest{Purchase: "free", Name: "u"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unknown purchase: %v", err)
	}
}
