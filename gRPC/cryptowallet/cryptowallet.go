package cryptowallet

import (
	"fmt"
    "os"

	"crypto/sha256"
    "github.com/mr-tron/base58"
    "github.com/btcsuite/btcd/btcutil"
    "github.com/btcsuite/btcd/btcutil/hdkeychain"
    "github.com/btcsuite/btcd/chaincfg"
    //"github.com/tyler-smith/go-bip39"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
)

func publicChildKey(xpub string,index uint32)(*hdkeychain.ExtendedKey, error){
	publicKey,err:=hdkeychain.NewKeyFromString(xpub)
	if err !=nil{
		fmt.Println(err)
		return nil,err
	}
    external,err:=publicKey.Derive(0)
	if err != nil{
		fmt.Println(err)
		return nil,err
	}
	child,err:=external.Derive(index)
	if err !=nil{
		fmt.Println(err)
		return nil,err
	}
	return child,nil
}

func generateBTCAddress(
    child *hdkeychain.ExtendedKey,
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
        &chaincfg.MainNetParams,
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
//Получение адреса для оплаты
func GetAddr()string{
    xpub:=os.Getenv("xpubBit")
    index:=1
    uindex:=uint32(index)
    key,err:=publicChildKey(xpub,uindex)
    if err != nil{
        fmt.Println(err)
        return ""
    }
    finalkey,err:=generateBTCAddress(key)
    if err!=nil{
        fmt.Println(err)
        return ""
    }
    return finalkey
}
