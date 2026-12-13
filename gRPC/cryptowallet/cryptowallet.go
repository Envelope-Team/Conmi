package cryptowallet

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"golang.org/x/crypto/sha3"
)

// NetworkType определяет семейство блокчейна. Ethereum здесь означает EVM-
// совместимые сети: один и тот же адрес работает в Ethereum, Polygon, Arbitrum,
// Base и других сетях, а список отслеживаемых сетей задаётся в ethereummonitor.
type NetworkType string

const (
	NetworkBitcoin  NetworkType = "bitcoin"
	NetworkEthereum NetworkType = "ethereum"
)

// Network описывает выбранное семейство/сеть.
//
// Для Bitcoin Params и EsploraURL содержат параметры конкретной сети.
// Для Ethereum Kind == NetworkEthereum, а конкретные EVM-сети (chain ID и RPC)
// задаются отдельно в ethereummonitor.Config.Networks.
type Network struct {
	// Имя сети/семейства для приложения и базы данных.
	Name string
	// Семейство блокчейна: Bitcoin или Ethereum (EVM).
	Kind NetworkType
	// Параметры btcd: префиксы адресов и расширенных ключей (только Bitcoin).
	Params *chaincfg.Params
	// Esplora API для проверки платежей (только Bitcoin).
	EsploraURL string
}

var networks = map[string]Network{
	"mainnet": {
		Name: "bitcoin-mainnet", Kind: NetworkBitcoin,
		Params: &chaincfg.MainNetParams, EsploraURL: "https://blockstream.info/api",
	},
	"testnet4": {
		Name: "bitcoin-testnet", Kind: NetworkBitcoin,
		Params: &chaincfg.TestNet4Params, EsploraURL: "https://blockstream.info/testnet4/api",
	},
}

// LookupNetwork возвращает сеть по имени.
// Пустое значение — Bitcoin mainnet. Ethereum возвращается как семейство EVM,
// поскольку конкретные EVM-сети выбираются отдельно в конфигурации монитора.
func LookupNetwork(name string) (Network, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "mainnet"
	}

	switch name {
	case "ethereum", "eth", "evm":
		return Network{Name: "ethereum", Kind: NetworkEthereum}, nil
	}

	n, ok := networks[name]
	if !ok {
		return Network{}, fmt.Errorf(
			"неизвестная сеть %q: допустимы mainnet, testnet4 и ethereum",
			name,
		)
	}
	return n, nil
}

// Wallet выдаёт адреса для приёма платежей из расширенного публичного ключа.
// Для Bitcoin и Ethereum используются отдельные конструкторы, чтобы случайно
// не вывести адреса из xpub, предназначенного для другого derivation path.
type Wallet struct {
	external *hdkeychain.ExtendedKey // внешняя ветка /0
	net      *chaincfg.Params        // только для Bitcoin
	kind     NetworkType
}

// NewBTCWallet проверяет ключ и готовит ветку внешних Bitcoin-адресов.
// Принимается только публичный ключ той сети, в которой работает сервер.
func NewBTCWallet(xpub string, net *chaincfg.Params) (*Wallet, error) {
	if xpub == "" {
		return nil, fmt.Errorf("xpub не задан")
	}
	if net == nil {
		return nil, fmt.Errorf("сеть не задана")
	}
	account, err := hdkeychain.NewKeyFromString(xpub)
	if err != nil {
		return nil, fmt.Errorf("xpub не разобран: %w", err)
	}
	// Серверу для приёма платежей нужен только публичный ключ. Приватный
	// ключ отклоняем: его утечка с сервера означала бы потерю всех средств.
	if account.IsPrivate() {
		return nil, fmt.Errorf("указан приватный ключ (xprv): серверу нужен только xpub")
	}
	// Ключ другой сети дал бы адреса, на которые клиент не сможет заплатить
	// (например, tb1… вместо bc1…). zpub/vpub тоже не подходят: у них другие префиксы.
	if !account.IsForNet(net) {
		return nil, fmt.Errorf("ключ не относится к сети %s: проверьте BTC_NETWORK и xpubBit", net.Name)
	}
	external, err := account.Derive(0)
	if err != nil {
		return nil, fmt.Errorf("вывод ветки m/0: %w", err)
	}
	return &Wallet{external: external, net: net, kind: NetworkBitcoin}, nil
}

// NewETHWallet проверяет Ethereum account-level xpub и готовит внешнюю ветку.
// Ожидается xpub, соответствующий m/44'/60'/0'; здесь из него выводится /0,
// а ETHAddress(index) выводит следующий уровень /index.
//
// Ethereum-адреса не зависят от конкретной EVM-сети, поэтому chain ID или RPC
// URL этому конструктору не нужны. Приватные ключи (xprv) отклоняются.
func NewETHWallet(xpub string) (*Wallet, error) {
	xpub = strings.TrimSpace(xpub)
	if xpub == "" {
		return nil, fmt.Errorf("Ethereum xpub не задан")
	}

	account, err := hdkeychain.NewKeyFromString(xpub)
	if err != nil {
		return nil, fmt.Errorf("Ethereum xpub не разобран: %w", err)
	}
	if account.IsPrivate() {
		return nil, fmt.Errorf("указан приватный ключ (xprv): серверу нужен только Ethereum xpub")
	}

	external, err := account.Derive(0)
	if err != nil {
		return nil, fmt.Errorf("вывод Ethereum-ветки m/44'/60'/0'/0: %w", err)
	}

	return &Wallet{external: external, kind: NetworkEthereum}, nil
}

// BTCAddress возвращает P2WPKH-адрес (bc1…/tb1…) с индексом index в ветке m/0.
// Каждому заказу нужен свой индекс, иначе платежи разных заказов смешаются.
func (w *Wallet) BTCAddress(index uint32) (string, error) {
	if w == nil || w.kind != NetworkBitcoin || w.external == nil || w.net == nil {
		return "", fmt.Errorf("кошелёк не инициализирован для Bitcoin")
	}
	// Из xpub выводятся только «обычные» (не hardened) индексы: 0 … 2^31-1.
	if index >= hdkeychain.HardenedKeyStart {
		return "", fmt.Errorf("индекс адреса %d вне допустимого диапазона", index)
	}
	child, err := w.external.Derive(index)
	if err != nil {
		return "", err
	}
	pub, err := child.ECPubKey()
	if err != nil {
		return "", err
	}
	// P2WPKH: HASH160 сжатого публичного ключа.
	address, err := btcutil.NewAddressWitnessPubKeyHash(btcutil.Hash160(pub.SerializeCompressed()), w.net)
	if err != nil {
		return "", err
	}
	return address.EncodeAddress(), nil
}

// ETHAddress возвращает Ethereum-адрес для index в ветке
// m/44'/60'/0'/0/index. Адрес вычисляется из несжатого secp256k1 public key:
// последние 20 байт Keccak-256 от ключа без префикса 0x04.
// Возвращается EIP-55 checksum-форма (0x...).
func (w *Wallet) ETHAddress(index uint32) (string, error) {
	if w == nil || w.kind != NetworkEthereum || w.external == nil {
		return "", fmt.Errorf("кошелёк не инициализирован для Ethereum")
	}
	if index >= hdkeychain.HardenedKeyStart {
		return "", fmt.Errorf("индекс Ethereum-адреса %d вне допустимого диапазона", index)
	}

	child, err := w.external.Derive(index)
	if err != nil {
		return "", fmt.Errorf("вывод Ethereum-адреса с индексом %d: %w", index, err)
	}
	pub, err := child.ECPubKey()
	if err != nil {
		return "", fmt.Errorf("получение публичного ключа Ethereum: %w", err)
	}

	uncompressed := pub.SerializeUncompressed()
	if len(uncompressed) != 65 || uncompressed[0] != 0x04 {
		return "", fmt.Errorf("не удалось получить несжатый публичный ключ Ethereum")
	}

	publicKeyHash := keccak256(uncompressed[1:])
	return checksumETHAddress(publicKeyHash[len(publicKeyHash)-20:]), nil
}

func keccak256(data []byte) []byte {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(data)
	return h.Sum(nil)
}

// checksumETHAddress формирует EIP-55 checksum для 20-байтового адреса.
func checksumETHAddress(address []byte) string {
	lower := hex.EncodeToString(address)
	hash := keccak256([]byte(lower))
	result := []byte(lower)

	for i, char := range result {
		if char < 'a' || char > 'f' {
			continue
		}
		nibble := hash[i/2]
		if i%2 == 0 {
			nibble >>= 4
		} else {
			nibble &= 0x0f
		}
		if nibble >= 8 {
			result[i] = char - ('a' - 'A')
		}
	}

	return "0x" + string(result)
}
