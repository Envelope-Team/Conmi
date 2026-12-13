// Command walletgen creates two independent HD-wallet profiles:
// production (Bitcoin mainnet + EVM) and test (Bitcoin testnet4 + EVM testnets).
//
// It writes all recovery material to a new 0600 text file and never prints
// mnemonic phrases or private keys to stdout. Run this command on an offline,
// trusted machine. The output file is intentionally plaintext for offline
// backup convenience and must be protected accordingly.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"Server/cryptowallet"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/tyler-smith/go-bip39"
)

const (
	bip39Passphrase = ""
	firstAddress    = uint32(0)
)

type walletProfile struct {
	Name string

	Mnemonic string
	SeedHex  string

	BitcoinNetwork      string
	BitcoinAccountPath  string
	BitcoinAddressPath  string
	BitcoinAccountXPrv  string
	BitcoinAccountXPub  string
	BitcoinFirstAddress string
	BitcoinFirstWIF     string
	BitcoinFirstPrivHex string

	EthereumAccountPath  string
	EthereumAddressPath  string
	EthereumAccountXPrv  string
	EthereumAccountXPub  string
	EthereumFirstAddress string
	EthereumFirstPrivHex string
}

func main() {
	out := flag.String("out", "wallet-secrets.txt", "path to the plaintext wallet backup file (must not already exist)")
	flag.Parse()

	if err := run(strings.TrimSpace(*out)); err != nil {
		fmt.Fprintln(os.Stderr, "walletgen:", err)
		os.Exit(1)
	}
	fmt.Printf("Wallet backup created: %s\n", *out)
	fmt.Println("IMPORTANT: this file contains recovery phrases and private keys. Keep it offline and private.")
}

func run(outputPath string) error {
	if outputPath == "" {
		return errors.New("output path is empty")
	}

	production, err := generateProfile("PRODUCTION", &chaincfg.MainNetParams, 0)
	if err != nil {
		return fmt.Errorf("generate production profile: %w", err)
	}
	test, err := generateProfile("TEST", &chaincfg.TestNet4Params, 1)
	if err != nil {
		return fmt.Errorf("generate test profile: %w", err)
	}

	if err := writeProfiles(outputPath, []walletProfile{production, test}); err != nil {
		return err
	}
	return nil
}

// generateProfile generates a fresh 24-word BIP-39 mnemonic and derives BTC
// BIP-84 and ETH BIP-44 account keys from its seed. The production and test
// profiles call this separately and therefore receive independent mnemonics.
func generateProfile(name string, btcNet *chaincfg.Params, btcCoinType uint32) (walletProfile, error) {
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return walletProfile{}, fmt.Errorf("create BIP-39 entropy: %w", err)
	}
	defer wipe(entropy)

	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return walletProfile{}, fmt.Errorf("create BIP-39 mnemonic: %w", err)
	}
	seed := bip39.NewSeed(mnemonic, bip39Passphrase)
	defer wipe(seed)

	return buildProfile(name, mnemonic, seed, btcNet, btcCoinType)
}

func buildProfile(name, mnemonic string, seed []byte, btcNet *chaincfg.Params, btcCoinType uint32) (walletProfile, error) {
	if btcNet == nil {
		return walletProfile{}, errors.New("Bitcoin network parameters are nil")
	}
	if !bip39.IsMnemonicValid(mnemonic) {
		return walletProfile{}, errors.New("invalid BIP-39 mnemonic")
	}

	profile := walletProfile{
		Name:                name,
		Mnemonic:            mnemonic,
		SeedHex:             fmt.Sprintf("%x", seed),
		BitcoinNetwork:      btcNet.Name,
		BitcoinAccountPath:  fmt.Sprintf("m/84'/%d'/0'", btcCoinType),
		BitcoinAddressPath:  fmt.Sprintf("m/84'/%d'/0'/0/%d", btcCoinType, firstAddress),
		EthereumAccountPath: "m/44'/60'/0'",
		EthereumAddressPath: fmt.Sprintf("m/44'/60'/0'/0/%d", firstAddress),
	}

	// Bitcoin account key. The project derives /0/index from this account xpub.
	btcMaster, err := hdkeychain.NewMaster(seed, btcNet)
	if err != nil {
		return walletProfile{}, fmt.Errorf("create Bitcoin master key: %w", err)
	}
	defer btcMaster.Zero()

	btcAccount, err := derivePath(btcMaster,
		hardened(84), hardened(btcCoinType), hardened(0),
	)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive Bitcoin account: %w", err)
	}
	defer btcAccount.Zero()

	profile.BitcoinAccountXPrv = btcAccount.String()
	btcAccountPublic, err := btcAccount.Neuter()
	if err != nil {
		return walletProfile{}, fmt.Errorf("neuter Bitcoin account key: %w", err)
	}
	profile.BitcoinAccountXPub = btcAccountPublic.String()
	btcAccountPublic.Zero()

	btcWallet, err := cryptowallet.NewBTCWallet(profile.BitcoinAccountXPub, btcNet)
	if err != nil {
		return walletProfile{}, fmt.Errorf("initialize Bitcoin wallet: %w", err)
	}
	profile.BitcoinFirstAddress, err = btcWallet.BTCAddress(firstAddress)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive first Bitcoin address: %w", err)
	}

	btcFirstKey, err := derivePath(btcAccount, 0, firstAddress)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive first Bitcoin private key: %w", err)
	}
	defer btcFirstKey.Zero()
	btcPrivate, err := btcFirstKey.ECPrivKey()
	if err != nil {
		return walletProfile{}, fmt.Errorf("read first Bitcoin private key: %w", err)
	}
	btcPrivateBytes := btcPrivate.Serialize()
	profile.BitcoinFirstPrivHex = fmt.Sprintf("%x", btcPrivateBytes)
	wipe(btcPrivateBytes)

	btcWIF, err := btcutil.NewWIF(btcPrivate, btcNet, true)
	if err != nil {
		return walletProfile{}, fmt.Errorf("encode Bitcoin WIF: %w", err)
	}
	profile.BitcoinFirstWIF = btcWIF.String()

	// Ethereum extended-key serialization uses the conventional xpub version
	// bytes. Ethereum addresses themselves are not tied to a chain ID/network.
	ethMaster, err := hdkeychain.NewMaster(seed, &chaincfg.MainNetParams)
	if err != nil {
		return walletProfile{}, fmt.Errorf("create Ethereum master key: %w", err)
	}
	defer ethMaster.Zero()

	ethAccount, err := derivePath(ethMaster,
		hardened(44), hardened(60), hardened(0),
	)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive Ethereum account: %w", err)
	}
	defer ethAccount.Zero()

	profile.EthereumAccountXPrv = ethAccount.String()
	ethAccountPublic, err := ethAccount.Neuter()
	if err != nil {
		return walletProfile{}, fmt.Errorf("neuter Ethereum account key: %w", err)
	}
	profile.EthereumAccountXPub = ethAccountPublic.String()
	ethAccountPublic.Zero()

	ethWallet, err := cryptowallet.NewETHWallet(profile.EthereumAccountXPub)
	if err != nil {
		return walletProfile{}, fmt.Errorf("initialize Ethereum wallet: %w", err)
	}
	profile.EthereumFirstAddress, err = ethWallet.ETHAddress(firstAddress)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive first Ethereum address: %w", err)
	}

	ethFirstKey, err := derivePath(ethAccount, 0, firstAddress)
	if err != nil {
		return walletProfile{}, fmt.Errorf("derive first Ethereum private key: %w", err)
	}
	defer ethFirstKey.Zero()
	ethPrivate, err := ethFirstKey.ECPrivKey()
	if err != nil {
		return walletProfile{}, fmt.Errorf("read first Ethereum private key: %w", err)
	}
	ethPrivateBytes := ethPrivate.Serialize()
	profile.EthereumFirstPrivHex = fmt.Sprintf("0x%x", ethPrivateBytes)
	wipe(ethPrivateBytes)

	return profile, nil
}

func derivePath(root *hdkeychain.ExtendedKey, path ...uint32) (*hdkeychain.ExtendedKey, error) {
	if root == nil {
		return nil, errors.New("root extended key is nil")
	}
	current := root
	owned := false
	for _, index := range path {
		next, err := current.Derive(index)
		if err != nil {
			if owned {
				current.Zero()
			}
			return nil, err
		}
		if owned {
			current.Zero()
		}
		current = next
		owned = true
	}
	if !owned {
		return nil, errors.New("derivation path is empty")
	}
	return current, nil
}

func hardened(index uint32) uint32 {
	return hdkeychain.HardenedKeyStart + index
}

func writeProfiles(path string, profiles []walletProfile) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create output file %q (existing files are never overwritten): %w", path, err)
	}
	created := true
	defer func() {
		_ = file.Close()
		if created {
			_ = os.Remove(path)
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return fmt.Errorf("set output file permissions: %w", err)
	}

	writer := bufio.NewWriter(file)
	if _, err := fmt.Fprintln(writer, "WALLET BACKUP — SECRET MATERIAL"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "Generated by cmd/walletgen. Keep this file offline and private."); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "BIP-39 passphrase: empty (no optional passphrase was used)"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "The production and test sections use DIFFERENT random mnemonics."); err != nil {
		return err
	}

	for _, profile := range profiles {
		if _, err := fmt.Fprintf(writer, "\n================================================================\n%s PROFILE\n================================================================\n", profile.Name); err != nil {
			return err
		}
		fields := []struct{ label, value string }{
			{"BIP39_MNEMONIC (24 words — SECRET)", profile.Mnemonic},
			{"BIP39_SEED_HEX (SECRET)", profile.SeedHex},
			{"BITCOIN_NETWORK", profile.BitcoinNetwork},
			{"BITCOIN_ACCOUNT_PATH", profile.BitcoinAccountPath},
			{"BITCOIN_ACCOUNT_XPRV (SECRET — never put on server)", profile.BitcoinAccountXPrv},
			{"BITCOIN_ACCOUNT_XPUB (copy to xpubBit)", profile.BitcoinAccountXPub},
			{"BITCOIN_FIRST_ADDRESS_PATH", profile.BitcoinAddressPath},
			{"BITCOIN_FIRST_ADDRESS", profile.BitcoinFirstAddress},
			{"BITCOIN_FIRST_ADDRESS_PRIVATE_WIF (SECRET)", profile.BitcoinFirstWIF},
			{"BITCOIN_FIRST_ADDRESS_PRIVATE_HEX (SECRET)", profile.BitcoinFirstPrivHex},
			{"ETHEREUM_ACCOUNT_PATH", profile.EthereumAccountPath},
			{"ETHEREUM_ACCOUNT_XPRV (SECRET — never put on server)", profile.EthereumAccountXPrv},
			{"ETHEREUM_ACCOUNT_XPUB (copy to xpubEth)", profile.EthereumAccountXPub},
			{"ETHEREUM_FIRST_ADDRESS_PATH", profile.EthereumAddressPath},
			{"ETHEREUM_FIRST_ADDRESS", profile.EthereumFirstAddress},
			{"ETHEREUM_FIRST_ADDRESS_PRIVATE_KEY (SECRET)", profile.EthereumFirstPrivHex},
		}
		for _, field := range fields {
			if _, err := fmt.Fprintf(writer, "\n%s:\n%s\n", field.label, field.value); err != nil {
				return err
			}
		}
	}

	if err := writer.Flush(); err != nil {
		return fmt.Errorf("write wallet backup: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync wallet backup: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close wallet backup: %w", err)
	}
	created = false
	return nil
}

func wipe(value []byte) {
	for i := range value {
		value[i] = 0
	}
}
