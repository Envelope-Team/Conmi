package cryptowallet

import (
	"fmt"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
)

// Network описывает сеть Bitcoin, в которой работает сервер.
//
// Раньше сеть была зашита в код в трёх местах (кошелёк, каталог, монитор),
// проверка «ключ от основной сети» была закомментирована, а README обещал
// только mainnet. Теперь сеть выбирается одной переменной BTC_NETWORK.
type Network struct {
	// Имя сети в базе данных (столбец network). Для testnet4 оставлено
	// прежнее имя "bitcoin-testnet", чтобы уже созданные заказы остались своими.
	Name string
	// Параметры btcd: префиксы адресов и расширенных ключей.
	Params *chaincfg.Params
	// Esplora API для проверки платежей.
	EsploraURL string
}

var networks = map[string]Network{
	"mainnet":  {Name: "bitcoin-mainnet", Params: &chaincfg.MainNetParams, EsploraURL: "https://blockstream.info/api"},
	"testnet4": {Name: "bitcoin-testnet", Params: &chaincfg.TestNet4Params, EsploraURL: "https://blockstream.info/testnet4/api"},
}

// LookupNetwork возвращает сеть по значению BTC_NETWORK. Пустое значение — mainnet.
func LookupNetwork(name string) (Network, error) {
	if name == "" {
		name = "mainnet"
	}
	n, ok := networks[name]
	if !ok {
		return Network{}, fmt.Errorf("неизвестная сеть %q: допустимы mainnet и testnet4", name)
	}
	return n, nil
}

// Wallet выдаёт адреса для оплаты из расширенного ПУБЛИЧНОГО ключа (xpub/tpub).
// Ключ разбирается и проверяется один раз при старте, а адрес выводится по
// уникальному индексу, который выдаёт база данных (см. database).
type Wallet struct {
	external *hdkeychain.ExtendedKey // ветка m/0 внешних (приёмных) адресов
	net      *chaincfg.Params
}

// NewBTCWallet проверяет ключ и готовит ветку внешних адресов.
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
	return &Wallet{external: external, net: net}, nil
}

// BTCAddress возвращает P2WPKH-адрес (bc1…/tb1…) с индексом index в ветке m/0.
// Каждому заказу нужен свой индекс, иначе платежи разных заказов смешаются.
func (w *Wallet) BTCAddress(index uint32) (string, error) {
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
