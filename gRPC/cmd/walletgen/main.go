// Генератор тестовых кошельков Testnet4 (покупатель и продавец).
//
//	go run ./cmd/walletgen [файл]
//
// В файл пишутся seed-фразы. Он в .gitignore (wallets_*.txt): раньше такой
// файл попал в репозиторий, и эти seed-фразы навсегда остались в истории git.
// Не используйте сгенерированные здесь ключи в основной сети.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"

	bip39 "github.com/tyler-smith/go-bip39"
)

const (
	NetworkName = "Bitcoin Testnet4"

	AddressPath = "m/84'/1'/0'/0/0"
	AccountPath = "m/84'/1'/0'"
)

// Wallet содержит данные одного кошелька.
type Wallet struct {
	Mnemonic string
	Address  string
}

// Wallets содержит данные покупателя и продавца.
type Wallets struct {
	Buyer  Wallet
	Seller Wallet

	// Account-level extended public key продавца.
	SellerXPub string
}

func main() {

	outputFile := "wallets_testnet.txt"

	// Можно передать другое имя файла аргументом.
	if len(os.Args) > 2 {
		fmt.Println("Usage: go run ./cmd/walletgen [output_file]")
		os.Exit(2)
	}

	if len(os.Args) == 2 {
		outputFile = os.Args[1]
	}

	fmt.Println("Starting Bitcoin Testnet4 wallet generator...")

	// Генерируем два кошелька.
	wallets, err := generateWallets()
	if err != nil {
		fmt.Println("Wallet generation error:", err)
		os.Exit(1)
	}

	// Сохраняем результаты.
	err = saveToFile(outputFile, wallets)
	if err != nil {
		fmt.Println("File saving error:", err)
		os.Exit(1)
	}

	fmt.Println("================================")
	fmt.Println("Wallets successfully generated!")
	fmt.Println("Network:", NetworkName)
	fmt.Println("Output file:", outputFile)
	fmt.Println("Buyer address:", wallets.Buyer.Address)
	fmt.Println("Seller address:", wallets.Seller.Address)
	fmt.Println("Seller public key:", wallets.SellerXPub[:4]+"...")
	fmt.Println("================================")
}

// generateWallets создаёт покупателя и продавца.
func generateWallets() (*Wallets, error) {

	// Покупатель.
	buyer, _, err := generateWallet(false)
	if err != nil {
		return nil, fmt.Errorf("buyer: %w", err)
	}

	// Продавец.
	seller, sellerXPub, err := generateWallet(true)
	if err != nil {
		return nil, fmt.Errorf("seller: %w", err)
	}

	return &Wallets{
		Buyer:      buyer,
		Seller:     seller,
		SellerXPub: sellerXPub,
	}, nil
}

// generateWallet создаёт отдельный HD-кошелёк.
func generateWallet(withXPub bool) (Wallet, string, error) {

	// 256 бит энтропии = 24 слова BIP-39.
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("entropy: %w", err)
	}
	defer wipe(entropy)

	// Создаём seed phrase.
	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("mnemonic: %w", err)
	}

	// Получаем BIP-39 seed.
	seed := bip39.NewSeed(mnemonic, "")
	defer wipe(seed)

	// Создаём master key для Testnet4.
	masterKey, err := hdkeychain.NewMaster(
		seed,
		&chaincfg.TestNet4Params,
	)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("master key: %w", err)
	}
	defer masterKey.Zero()

	// m/84'
	purposeKey, err := masterKey.Derive(
		hdkeychain.HardenedKeyStart + 84,
	)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("purpose: %w", err)
	}
	defer purposeKey.Zero()

	// m/84'/1'
	coinTypeKey, err := purposeKey.Derive(
		hdkeychain.HardenedKeyStart + 1,
	)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("coin type: %w", err)
	}
	defer coinTypeKey.Zero()

	// m/84'/1'/0'
	accountKey, err := coinTypeKey.Derive(
		hdkeychain.HardenedKeyStart,
	)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("account: %w", err)
	}
	defer accountKey.Zero()

	// m/84'/1'/0'/0
	externalKey, err := accountKey.Derive(0)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("external chain: %w", err)
	}
	defer externalKey.Zero()

	// m/84'/1'/0'/0/0
	addressKey, err := externalKey.Derive(0)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("address key: %w", err)
	}
	defer addressKey.Zero()

	// Получаем публичный ключ.
	publicKey, err := addressKey.ECPubKey()
	if err != nil {
		return Wallet{}, "", fmt.Errorf("public key: %w", err)
	}

	// Создаём HASH160.
	publicKeyHash := btcutil.Hash160(
		publicKey.SerializeCompressed(),
	)

	// Создаём Native SegWit адрес tb1...
	address, err := btcutil.NewAddressWitnessPubKeyHash(
		publicKeyHash,
		&chaincfg.TestNet4Params,
	)
	if err != nil {
		return Wallet{}, "", fmt.Errorf("bitcoin address: %w", err)
	}

	var xpub string

	// Только для продавца создаём account-level extended public key.
	if withXPub {

		accountPublicKey, err := accountKey.Neuter()
		if err != nil {
			return Wallet{}, "", fmt.Errorf("neuter account key: %w", err)
		}
		defer accountPublicKey.Zero()

		// Для тестовой сети стандартный префикс tpub.
		xpub = accountPublicKey.String()

		// Проверяем совместимость с твоим NewKeyFromString().
		parsedKey, err := hdkeychain.NewKeyFromString(xpub)
		if err != nil {
			return Wallet{}, "", fmt.Errorf(
				"generated tpub cannot be parsed: %w", err,
			)
		}
		defer parsedKey.Zero()

		if parsedKey.IsPrivate() {
			return Wallet{}, "", fmt.Errorf(
				"expected public extended key, got private key",
			)
		}
	}

	return Wallet{
		Mnemonic: mnemonic,
		Address:  address.EncodeAddress(),
	}, xpub, nil
}

// saveToFile записывает данные в текстовый файл.
// Существующий файл не перезаписывается.
func saveToFile(path string, wallets *Wallets) error {

	if wallets == nil {
		return fmt.Errorf("wallets is nil")
	}

	var builder strings.Builder

	builder.WriteString("BITCOIN TESTNET4 WALLET GENERATOR\n")
	builder.WriteString("====================================\n\n")

	fmt.Fprintf(&builder, "Network: %s\n", NetworkName)
	fmt.Fprintf(&builder, "Address path: %s\n", AddressPath)
	fmt.Fprintf(&builder, "Account path: %s\n\n", AccountPath)

	builder.WriteString("========== BUYER ==========\n\n")

	fmt.Fprintf(
		&builder,
		"Seed phrase:\n%s\n\n",
		wallets.Buyer.Mnemonic,
	)

	fmt.Fprintf(
		&builder,
		"Bitcoin address:\n%s\n\n",
		wallets.Buyer.Address,
	)

	builder.WriteString("========== SELLER ==========\n\n")

	fmt.Fprintf(
		&builder,
		"Seed phrase:\n%s\n\n",
		wallets.Seller.Mnemonic,
	)

	fmt.Fprintf(
		&builder,
		"Bitcoin address:\n%s\n\n",
		wallets.Seller.Address,
	)

	fmt.Fprintf(
		&builder,
		"Seller account extended public key (tpub):\n%s\n",
		wallets.SellerXPub,
	)

	// Создаём новый файл с правами владельца.
	file, err := os.OpenFile(
		path,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}

	ok := false

	defer func() {
		if !ok {
			_ = file.Close()
			_ = os.Remove(path)
		}
	}()

	if err := file.Chmod(0600); err != nil {
		return fmt.Errorf("file permissions: %w", err)
	}

	if _, err := io.WriteString(file, builder.String()); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync file: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close file: %w", err)
	}

	ok = true

	return nil
}

// Очистка временных массивов с чувствительными данными.
func wipe(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
