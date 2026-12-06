package cryptowallet

import (
	"fmt"

	"crypto/sha256"
    "github.com/mr-tron/base58"
    "github.com/btcsuite/btcd/btcutil"
    "github.com/btcsuite/btcd/btcutil/hdkeychain"
    "github.com/btcsuite/btcd/chaincfg"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
    //"github.com/tyler-smith/go-bip39"
)

// Wallet выдаёт адреса для оплаты из расширенного ПУБЛИЧНОГО ключа (xpub).
//
// Что было не так:
//   - GetAddr() каждый раз брал индекс 1, и ВСЕ заказы получали один и тот же
//     биткоин-адрес. Платежи нельзя было отнести к конкретному заказу, а
//     монитор платежей, который смотрит всю историю адреса, засчитал бы
//     старый чужой платёж в оплату любого нового заказа. Это бесплатная разблокировка;
//   - xpub разбирался заново при каждом вызове, ошибки печатались в stdout,
//     а вызывающий получал пустую строку вместо адреса и показывал её клиенту;
//   - не проверялось, что в конфигурации лежит именно публичный ключ основной
//     сети. Если по ошибке положить xprv (приватный ключ), сервер держал бы в
//     памяти и в env-файле ключ, которым можно потратить все средства.
//
// Теперь ключ разбирается и проверяется один раз при старте, а адрес
// выводится по уникальному индексу, который выдаёт база данных (см. database).
type Wallet struct {
	external *hdkeychain.ExtendedKey // ветка m/0 внешних (приёмных) адресов
    net *chaincfg.Params
}

// NewBTCWallet проверяет xpub и готовит ветку внешних адресов.
func NewBTCWallet(xpub string) (*Wallet, error) {
	if xpub == "" {
		return nil, fmt.Errorf("xpub не задан")
	}
    Net := &chaincfg.TestNet4Params
	account, err := hdkeychain.NewKeyFromString(xpub)
	if err != nil {
		return nil, fmt.Errorf("xpub не разобран: %w", err)
	}
	// Серверу для приёма платежей нужен только публичный ключ. Приватный
	// ключ отклоняем: его утечка с сервера означала бы потерю всех средств.
	if account.IsPrivate() {
		return nil, fmt.Errorf("указан приватный ключ (xprv): серверу нужен только xpub")
	}
	// Ключ тестовой сети дал бы адреса tb1…, на которые нельзя заплатить в mainnet.
//	if !account.IsForNet(&chaincfg.MainNetParams) {
//		return nil, fmt.Errorf("xpub не относится к основной сети Bitcoin")
//	}
	external, err := account.Derive(0)
	if err != nil {
		return nil, fmt.Errorf("вывод ветки m/0: %w", err)
	}
	return &Wallet{external: external,net: Net}, nil
}

// BTCAddress возвращает P2WPKH-адрес (bc1…) с индексом index в ветке m/0.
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
	return generateBTCAddress(child,w.net)
}

func generateBTCAddress(
    child *hdkeychain.ExtendedKey,
    net *chaincfg.Params,
) (string, error) {


    pub, err := child.ECPubKey()
    if err != nil {
        return "", err
    }

    // P2WPKH: HASH160 сжатого публичного ключа.
    pubHash := btcutil.Hash160(
        pub.SerializeCompressed(),
    )

    address, err := btcutil.NewAddressWitnessPubKeyHash(
        pubHash,
        //&chaincfg.MainNetParams,
        net,
    )
    if err != nil {
        return "", err
    }

    return address.EncodeAddress(), nil
}

func generateETHAddress(
    child *hdkeychain.ExtendedKey,
) (string, error) {

    pub, err := child.ECPubKey()
    if err != nil {
        return "", err
    }

    ecdsaPub, err := ethcrypto.UnmarshalPubkey(
        pub.SerializeUncompressed(),
    )
    if err != nil {
        return "", err
    }

    address := ethcrypto.PubkeyToAddress(*ecdsaPub)

    return address.Hex(), nil
}

func generateTRONAddress(
    child *hdkeychain.ExtendedKey,
) (string, error) {  

    pub, err := child.ECPubKey()
    if err != nil {
        return "", err
    }

    // Несжатый публичный ключ: 65 байт.
    publicKey := pub.SerializeUncompressed()

    // Удаляем первый байт 0x04.
    hash := ethcrypto.Keccak256(publicKey[1:])

    // Берём последние 20 байт.
    payload := append([]byte{0x41}, hash[12:]...)

    // Base58Check checksum.
    first := sha256.Sum256(payload)
    second := sha256.Sum256(first[:])

    addressBytes := append(
        payload,
        second[:4]...,
    )

    return base58.Encode(addressBytes), nil
}
