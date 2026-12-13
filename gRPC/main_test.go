package main

import (
	"testing"
	"time"

	"Server/cryptowallet/data"
)

func TestEnvSlugAndSplitList(t *testing.T) {
	if got := envSlug("Arbitrum One"); got != "ARBITRUM_ONE" {
		t.Fatalf("envSlug = %q", got)
	}
	got := splitList(" ethereum-mainnet, arbitrum-one; base-mainnet\noptimism")
	want := []string{"ethereum-mainnet", "arbitrum-one", "base-mainnet", "optimism"}
	if len(got) != len(want) {
		t.Fatalf("splitList = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitList[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestLoadEthereumNetworks(t *testing.T) {
	t.Setenv("ETH_NETWORKS", "ethereum-mainnet,arbitrum-one")
	t.Setenv("ETH_CONFIRMATIONS", "15")
	t.Setenv("ETH_ETHEREUM_MAINNET_CHAIN_ID", "1")
	t.Setenv("ETH_ETHEREUM_MAINNET_RPC_URL", "https://eth.example/rpc")
	t.Setenv("ETH_ETHEREUM_MAINNET_NATIVE_SYMBOL", "ETH")
	t.Setenv("ETH_ETHEREUM_MAINNET_TOKENS", `[{"Address":"0x1111111111111111111111111111111111111111","Symbol":"USDC","Decimals":6}]`)
	t.Setenv("ETH_ARBITRUM_ONE_CHAIN_ID", "42161")
	t.Setenv("ETH_ARBITRUM_ONE_RPC_URLS", "https://arb1.example,https://arb2.example")
	t.Setenv("ETH_ARBITRUM_ONE_CONFIRMATIONS", "20")
	t.Setenv("ETH_ARBITRUM_ONE_START_BLOCK", "0")

	networks, options, err := loadEthereumNetworks()
	if err != nil {
		t.Fatalf("loadEthereumNetworks: %v", err)
	}
	if len(networks) != 2 || len(options) != 2 {
		t.Fatalf("got %d networks and %d options", len(networks), len(options))
	}
	if networks[0].ChainID != 1 || networks[0].RequiredConfirmations != 15 || networks[0].Tokens[0].Decimals != 6 {
		t.Fatalf("unexpected Ethereum network config: %#v", networks[0])
	}
	if networks[1].ChainID != 42161 || len(networks[1].RPCURLs) != 2 || networks[1].RequiredConfirmations != 20 || !networks[1].StartBlockSet {
		t.Fatalf("unexpected Arbitrum config: %#v", networks[1])
	}
	if options[0].TokenAddresses["usdc"] != "0x1111111111111111111111111111111111111111" {
		t.Fatalf("token lookup map incorrect: %#v", options[0].TokenAddresses)
	}
}

func TestLoadEthereumNetworksRejectsInvalidAndDuplicateNetworks(t *testing.T) {
	t.Setenv("ETH_NETWORKS", "ethereum-mainnet")
	t.Setenv("ETH_CONFIRMATIONS", "12")
	t.Setenv("ETH_ETHEREUM_MAINNET_CHAIN_ID", "0")
	t.Setenv("ETH_ETHEREUM_MAINNET_RPC_URL", "https://eth.example")
	if _, _, err := loadEthereumNetworks(); err == nil {
		t.Fatal("zero chain ID should fail")
	}

	t.Setenv("ETH_NETWORKS", "ethereum-mainnet,ethereum-mainnet")
	t.Setenv("ETH_ETHEREUM_MAINNET_CHAIN_ID", "1")
	if _, _, err := loadEthereumNetworks(); err == nil {
		t.Fatal("duplicate network should fail")
	}
}

func TestLoadEthereumNetworksRequiresRPC(t *testing.T) {
	t.Setenv("ETH_NETWORKS", "ethereum-mainnet")
	t.Setenv("ETH_CONFIRMATIONS", "12")
	t.Setenv("ETH_ETHEREUM_MAINNET_CHAIN_ID", "1")
	t.Setenv("ETH_ETHEREUM_MAINNET_RPC_URL", "")
	t.Setenv("ETH_ETHEREUM_MAINNET_RPC_URLS", "")
	if _, _, err := loadEthereumNetworks(); err == nil {
		t.Fatal("missing RPC endpoint should fail")
	}
}

func TestLoadPurchaseNetworks(t *testing.T) {
	t.Setenv("PURCHASE_NETWORKS", `{"Подписка.ETH":"arbitrum-one"}`)
	eth := []data.NetworkConfig{{Name: "arbitrum-one", ChainID: 42161}}
	got, err := loadPurchaseNetworks("bitcoin-mainnet", eth)
	if err != nil {
		t.Fatal(err)
	}
	if got["Подписка.ETH"] != "arbitrum-one" {
		t.Fatalf("unexpected mapping: %#v", got)
	}
	t.Setenv("PURCHASE_NETWORKS", `{"Подписка.ETH":"not-configured"}`)
	if _, err := loadPurchaseNetworks("bitcoin-mainnet", eth); err == nil {
		t.Fatal("unknown network mapping should fail")
	}
}

func TestLoadPurchaseAssets(t *testing.T) {
	t.Setenv("PURCHASE_ASSETS", `{"Подписка.ETH":"USDC"}`)
	got, err := loadPurchaseAssets()
	if err != nil {
		t.Fatal(err)
	}
	if got["Подписка.ETH"] != "USDC" {
		t.Fatalf("unexpected asset mapping: %#v", got)
	}
	t.Setenv("PURCHASE_ASSETS", "not-json")
	if _, err := loadPurchaseAssets(); err == nil {
		t.Fatal("invalid JSON should fail")
	}
}

func TestEnvIntAndDuration(t *testing.T) {
	t.Setenv("TEST_INTEGER", "7")
	if got, err := envInt("TEST_INTEGER", 3); err != nil || got != 7 {
		t.Fatalf("envInt = %d, %v", got, err)
	}
	t.Setenv("TEST_INTEGER", "0")
	if _, err := envInt("TEST_INTEGER", 3); err == nil {
		t.Fatal("zero integer should fail")
	}
	t.Setenv("TEST_DURATION", "2m")
	if got, err := envDuration("TEST_DURATION", time.Minute); err != nil || got != 2*time.Minute {
		t.Fatalf("envDuration = %v, %v", got, err)
	}
	t.Setenv("TEST_DURATION", "500ms")
	if _, err := envDuration("TEST_DURATION", time.Minute); err == nil {
		t.Fatal("duration shorter than one second should fail")
	}
}
