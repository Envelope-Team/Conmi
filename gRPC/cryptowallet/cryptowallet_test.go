package cryptowallet

import (
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
)

func keys(t *testing.T, net *chaincfg.Params) (xprv, xpub string) {
	t.Helper()
	master, err := hdkeychain.NewMaster(make([]byte, 32), net)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := master.Neuter()
	if err != nil {
		t.Fatal(err)
	}
	return master.String(), pub.String()
}

// Каждый индекс даёт свой адрес основной сети, а один индекс — всегда один и тот же адрес.
func TestUniqueAddresses(t *testing.T) {
	_, xpub := keys(t, &chaincfg.MainNetParams)
	w, err := NewBTCWallet(xpub)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := uint32(1); i <= 50; i++ {
		a, err := w.BTCAddress(i)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(a, "bc1q") || seen[a] {
			t.Fatalf("index %d: bad or repeated address %s", i, a)
		}
		seen[a] = true
	}
	again, _ := w.BTCAddress(7)
	first, _ := w.BTCAddress(7)
	if again != first {
		t.Fatal("address is not deterministic")
	}
	if _, err := w.BTCAddress(hdkeychain.HardenedKeyStart); err == nil {
		t.Fatal("hardened index must be rejected")
	}
}

// Приватный ключ, ключ тестовой сети и пустая строка отклоняются.
func TestRejectsUnsafeKeys(t *testing.T) {
	xprv, _ := keys(t, &chaincfg.MainNetParams)
	if _, err := NewBTCWallet(xprv); err == nil {
		t.Fatal("xprv must be rejected")
	}
	_, tpub := keys(t, &chaincfg.TestNet3Params)
	if _, err := NewBTCWallet(tpub); err == nil {
		t.Fatal("testnet key must be rejected")
	}
	if _, err := NewBTCWallet(""); err == nil {
		t.Fatal("empty key must be rejected")
	}
}
