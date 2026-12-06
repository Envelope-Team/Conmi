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

// Каждый индекс даёт свой адрес нужной сети, а один индекс — всегда один и тот же адрес.
func TestUniqueAddresses(t *testing.T) {
	for _, tc := range []struct {
		net    *chaincfg.Params
		prefix string
	}{
		{&chaincfg.MainNetParams, "bc1q"},
		{&chaincfg.TestNet4Params, "tb1q"},
	} {
		_, xpub := keys(t, tc.net)
		w, err := NewBTCWallet(xpub, tc.net)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for i := uint32(1); i <= 50; i++ {
			a, err := w.BTCAddress(i)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(a, tc.prefix) || seen[a] {
				t.Fatalf("%s index %d: bad or repeated address %s", tc.net.Name, i, a)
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
}

// Приватный ключ, ключ чужой сети и пустая строка отклоняются.
func TestRejectsUnsafeKeys(t *testing.T) {
	main := &chaincfg.MainNetParams
	xprv, xpub := keys(t, main)
	if _, err := NewBTCWallet(xprv, main); err == nil {
		t.Fatal("xprv must be rejected")
	}
	_, tpub := keys(t, &chaincfg.TestNet4Params)
	if _, err := NewBTCWallet(tpub, main); err == nil {
		t.Fatal("testnet key must be rejected on mainnet")
	}
	if _, err := NewBTCWallet(xpub, &chaincfg.TestNet4Params); err == nil {
		t.Fatal("mainnet key must be rejected on testnet")
	}
	if _, err := NewBTCWallet("", main); err == nil {
		t.Fatal("empty key must be rejected")
	}
}

func TestLookupNetwork(t *testing.T) {
	if n, err := LookupNetwork(""); err != nil || n.Name != "bitcoin-mainnet" {
		t.Fatalf("default network: %v %v", n, err)
	}
	if n, err := LookupNetwork("testnet4"); err != nil || n.Params != &chaincfg.TestNet4Params {
		t.Fatalf("testnet4: %v %v", n, err)
	}
	if _, err := LookupNetwork("regtest"); err == nil {
		t.Fatal("unknown network must be rejected")
	}
}
