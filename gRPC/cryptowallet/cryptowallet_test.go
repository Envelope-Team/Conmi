package cryptowallet

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
)

func deriveAccountXPub(t *testing.T, seed []byte, params *chaincfg.Params, path []uint32) string {
	t.Helper()
	key, err := hdkeychain.NewMaster(seed, params)
	if err != nil {
		t.Fatalf("NewMaster: %v", err)
	}
	for _, index := range path {
		key, err = key.Derive(index)
		if err != nil {
			t.Fatalf("Derive(%d): %v", index, err)
		}
	}
	public, err := key.Neuter()
	if err != nil {
		t.Fatalf("Neuter: %v", err)
	}
	return public.String()
}

func TestLookupNetwork(t *testing.T) {
	tests := []struct {
		name string
		want string
		kind NetworkType
	}{
		{"", "bitcoin-mainnet", NetworkBitcoin},
		{"mainnet", "bitcoin-mainnet", NetworkBitcoin},
		{"testnet4", "bitcoin-testnet", NetworkBitcoin},
		{"ethereum", "ethereum", NetworkEthereum},
		{"ETH", "ethereum", NetworkEthereum},
		{"evm", "ethereum", NetworkEthereum},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LookupNetwork(tt.name)
			if err != nil {
				t.Fatalf("LookupNetwork(%q): %v", tt.name, err)
			}
			if got.Name != tt.want || got.Kind != tt.kind {
				t.Fatalf("LookupNetwork(%q) = (%q, %q), want (%q, %q)", tt.name, got.Name, got.Kind, tt.want, tt.kind)
			}
		})
	}
	if _, err := LookupNetwork("unknown-network"); err == nil {
		t.Fatal("LookupNetwork should reject unknown network")
	}
}

func TestETHAddressDerivationAndBounds(t *testing.T) {
	seed := []byte("fixed deterministic test seed for wallet")
	accountXPub := deriveAccountXPub(t, seed, &chaincfg.MainNetParams, []uint32{
		hdkeychain.HardenedKeyStart + 44,
		hdkeychain.HardenedKeyStart + 60,
		hdkeychain.HardenedKeyStart,
	})
	wallet, err := NewETHWallet(accountXPub)
	if err != nil {
		t.Fatalf("NewETHWallet: %v", err)
	}

	first, err := wallet.ETHAddress(0)
	if err != nil {
		t.Fatalf("ETHAddress(0): %v", err)
	}
	again, err := wallet.ETHAddress(0)
	if err != nil {
		t.Fatalf("ETHAddress(0) second call: %v", err)
	}
	second, err := wallet.ETHAddress(1)
	if err != nil {
		t.Fatalf("ETHAddress(1): %v", err)
	}
	if first != again {
		t.Fatalf("same index produced different addresses: %s != %s", first, again)
	}
	if first == second {
		t.Fatalf("different indices produced the same address: %s", first)
	}
	if len(first) != 42 || !strings.HasPrefix(first, "0x") {
		t.Fatalf("invalid Ethereum address format: %q", first)
	}
	if _, err := wallet.ETHAddress(hdkeychain.HardenedKeyStart); err == nil {
		t.Fatal("ETHAddress should reject hardened child index")
	}
}

func TestNewETHWalletRejectsEmptyAndPrivateKeys(t *testing.T) {
	if _, err := NewETHWallet(""); err == nil {
		t.Fatal("empty xpub should fail")
	}
	master, err := hdkeychain.NewMaster([]byte("fixed deterministic test seed for wallet"), &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewETHWallet(master.String()); err == nil {
		t.Fatal("private extended key should fail")
	}
}

func TestBTCAddressDerivationAndWrongWalletGuards(t *testing.T) {
	seed := []byte("fixed deterministic test seed for bitcoin")
	xpub := deriveAccountXPub(t, seed, &chaincfg.MainNetParams, []uint32{
		hdkeychain.HardenedKeyStart + 84,
		hdkeychain.HardenedKeyStart,
		hdkeychain.HardenedKeyStart,
	})
	wallet, err := NewBTCWallet(xpub, &chaincfg.MainNetParams)
	if err != nil {
		t.Fatalf("NewBTCWallet: %v", err)
	}
	address, err := wallet.BTCAddress(0)
	if err != nil {
		t.Fatalf("BTCAddress: %v", err)
	}
	if !strings.HasPrefix(address, "bc1q") {
		t.Fatalf("expected mainnet bech32 address, got %q", address)
	}
	if _, err := wallet.ETHAddress(0); err == nil {
		t.Fatal("Bitcoin wallet must not derive Ethereum addresses")
	}
	if _, err := wallet.BTCAddress(hdkeychain.HardenedKeyStart); err == nil {
		t.Fatal("BTCAddress should reject hardened child index")
	}
}

func TestChecksumETHAddressEIP55Vector(t *testing.T) {
	address, err := hex.DecodeString("52908400098527886e0f7030069857d2e4169ee7")
	if err != nil {
		t.Fatal(err)
	}
	got := checksumETHAddress(address)
	want := "0x52908400098527886E0F7030069857D2E4169EE7"
	if got != want {
		t.Fatalf("checksumETHAddress = %s, want %s", got, want)
	}
}
