package bitcoinmonitor

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewRejectsPlainHTTP(t *testing.T) {
	if _, err := New(Config{BaseURL: "http://example.com/api", RequiredConfirmations: 1}); err == nil {
		t.Fatal("remote http must be rejected")
	}
	if _, err := New(Config{BaseURL: "https://example.com/api"}); err == nil {
		t.Fatal("zero confirmations must be rejected")
	}
}

const addr = "tb1qtest"

func tx(id string, confirmed bool, height int64, value int64, to string) string {
	return fmt.Sprintf(`{"txid":%q,"vin":[{"prevout":{"scriptpubkey_address":"tb1qother"}}],`+
		`"vout":[{"scriptpubkey_address":%q,"value":%d},{"scriptpubkey_address":"tb1qchange","value":7}],`+
		`"status":{"confirmed":%v,"block_height":%d}}`, id, to, value, confirmed, height)
}

// Поступления считаются по всем страницам, исходящие переводы и чужие выходы пропускаются.
func TestScanAddress(t *testing.T) {
	var first []string
	first = append(first, tx("mem", false, 0, 300, addr))
	for i := 0; i < esploraChainPage; i++ {
		first = append(first, tx(fmt.Sprintf("c%d", i), true, 100, 10, addr))
	}
	spend := `{"txid":"out","vin":[{"prevout":{"scriptpubkey_address":"` + addr + `"}}],` +
		`"vout":[{"scriptpubkey_address":"` + addr + `","value":5}],"status":{"confirmed":true,"block_height":101}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/address/" + addr + "/txs":
			fmt.Fprint(w, "["+strings.Join(first, ",")+"]")
		case "/address/" + addr + "/txs/chain/c24":
			fmt.Fprint(w, "["+tx("old", true, 90, 1000, addr)+","+spend+"]")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	m, err := New(Config{BaseURL: srv.URL, RequiredConfirmations: 2})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := m.ScanAddress(context.Background(), addr, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1+esploraChainPage+1 {
		t.Fatalf("expected %d payments, got %d", esploraChainPage+2, len(ps))
	}
	byID := map[string]Payment{}
	for _, p := range ps {
		byID[p.TxID] = p
	}
	if byID["mem"].Status != StatusMempool {
		t.Errorf("mempool: %+v", byID["mem"])
	}
	if p := byID["c0"]; p.Status != StatusConfirming || p.Confirmations != 1 {
		t.Errorf("1 confirmation: %+v", p)
	}
	if p := byID["old"]; p.Status != StatusReady || p.Confirmations != 11 || p.AmountSatoshi != 1000 {
		t.Errorf("second page: %+v", p)
	}
	if _, ok := byID["out"]; ok {
		t.Error("outgoing transfer must be ignored")
	}
}

func TestOrderStatus(t *testing.T) {
	ready := func(v int64) Payment { return Payment{AmountSatoshi: v, Confirmed: true, Status: StatusReady} }
	conf := func(v int64) Payment { return Payment{AmountSatoshi: v, Confirmed: true, Status: StatusConfirming} }
	mem := func(v int64) Payment { return Payment{AmountSatoshi: v, Status: StatusMempool} }
	cases := []struct {
		name string
		ps   []Payment
		want string
	}{
		{"nothing", nil, OrderWaiting},
		{"exact", []Payment{ready(2000)}, OrderCompleted},
		{"overpaid", []Payment{ready(2500)}, OrderCompleted},
		{"two parts", []Payment{ready(1500), ready(500)}, OrderCompleted},
		{"mempool only", []Payment{mem(2000)}, OrderDetected},
		{"confirming", []Payment{conf(2000)}, OrderConfirming},
		{"ready+mempool", []Payment{ready(1000), mem(1000)}, OrderConfirming},
		{"underpaid", []Payment{ready(1999)}, OrderUnderpaid},
		{"dust in mempool", []Payment{mem(1)}, OrderUnderpaid},
	}
	for _, c := range cases {
		if got := OrderStatus(c.ps, 2000); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
