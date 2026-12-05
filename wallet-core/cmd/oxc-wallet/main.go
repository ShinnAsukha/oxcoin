package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/keystore"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: oxc-wallet <derive|sign|encrypt-backup|decrypt-backup> [flags]")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "derive":
		fs := flag.NewFlagSet("derive", flag.ExitOnError)
		netName := fs.String("network", "regtest", "network name")
		mnemonicStr := fs.String("mnemonic", "", "BIP39 mnemonic (empty = generate new 12-word)")
		index := fs.Uint("index", 0, "address index")
		_ = fs.Parse(os.Args[2:])

		netCfg, err := network.ByName(*netName)
		if err != nil {
			fatal(err)
		}
		var mnemonic secrets.SecretString
		if *mnemonicStr == "" {
			mnemonic, err = hd.GenerateMnemonic(128)
			if err != nil {
				fatal(err)
			}
		} else {
			mnemonic = secrets.NewSecretString(*mnemonicStr)
			if err := hd.ValidateMnemonic(mnemonic); err != nil {
				fatal(err)
			}
		}
		seed, err := hd.MnemonicToSeed(mnemonic, secrets.NewSecretString(""))
		if err != nil {
			fatal(err)
		}
		defer seed.Zero()

		master, err := hd.NewMasterKey(seed)
		if err != nil {
			fatal(err)
		}
		defer master.Zero()

		addrKey, err := hd.DeriveBIP84AddressKey(master, netCfg, 0, 0, uint32(*index))
		if err != nil {
			fatal(err)
		}
		defer addrKey.Zero()

		addr, err := addrKey.P2WPKHAddress(netCfg)
		if err != nil {
			fatal(err)
		}
		desc, err := hd.WatchOnlyDescriptor(master, netCfg, 0)
		if err != nil {
			fatal(err)
		}
		out := map[string]any{
			"network":    netCfg.Name,
			"address":    addr,
			"descriptor": desc,
			"mnemonic":   mnemonic.Expose(),
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)

	case "sign":
		fs := flag.NewFlagSet("sign", flag.ExitOnError)
		netName := fs.String("network", "regtest", "network name")
		mnemonicStr := fs.String("mnemonic", "", "BIP39 mnemonic")
		index := fs.Uint("index", 0, "utxo key index")
		txid := fs.String("txid", "", "utxo txid")
		vout := fs.Uint("vout", 0, "utxo vout")
		utxoAmt := fs.Int64("utxo-sat", 0, "utxo amount in satoshis")
		toAddr := fs.String("to", "", "recipient address")
		amount := fs.Int64("amount-sat", 0, "amount in satoshis")
		changeAddr := fs.String("change", "", "change address")
		feeRate := fs.Int64("fee-rate", 2, "fee rate in sat/vB")
		_ = fs.Parse(os.Args[2:])

		netCfg, err := network.ByName(*netName)
		if err != nil {
			fatal(err)
		}
		mnemonic := secrets.NewSecretString(*mnemonicStr)
		seed, err := hd.MnemonicToSeed(mnemonic, secrets.NewSecretString(""))
		if err != nil {
			fatal(err)
		}
		defer seed.Zero()

		master, err := hd.NewMasterKey(seed)
		if err != nil {
			fatal(err)
		}
		defer master.Zero()

		k, err := hd.DeriveBIP84AddressKey(master, netCfg, 0, 0, uint32(*index))
		if err != nil {
			fatal(err)
		}
		defer k.Zero()

		rawHex, signedTxID, fee, err := tx.BuildAndSignP2WPKH(
			netCfg,
			[]tx.UTXO{{TxID: *txid, Vout: uint32(*vout), Amount: *utxoAmt, Key: k}},
			*toAddr,
			*amount,
			*changeAddr,
			*feeRate,
		)
		if err != nil {
			fatal(err)
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
			"txid":    signedTxID,
			"fee_sat": fee,
			"raw_hex": rawHex,
		})

	case "encrypt-backup":
		fs := flag.NewFlagSet("encrypt-backup", flag.ExitOnError)
		mnemonicStr := fs.String("mnemonic", "", "BIP39 mnemonic")
		passStr := fs.String("password", "", "encryption password")
		outPath := fs.String("out", "", "output .oxcwallet.json path")
		_ = fs.Parse(os.Args[2:])
		if *mnemonicStr == "" || *passStr == "" || *outPath == "" {
			fatal(fmt.Errorf("mnemonic, password, and out are required"))
		}
		m := secrets.NewSecretString(*mnemonicStr)
		if err := hd.ValidateMnemonic(m); err != nil {
			fatal(err)
		}
		enc, err := keystore.EncryptMnemonic(m, secrets.NewSecretString(*passStr))
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(*outPath, enc, 0o600); err != nil {
			fatal(err)
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "encrypted", "path": *outPath})

	case "decrypt-backup":
		fs := flag.NewFlagSet("decrypt-backup", flag.ExitOnError)
		inPath := fs.String("in", "", "input .oxcwallet.json path")
		passStr := fs.String("password", "", "decryption password")
		_ = fs.Parse(os.Args[2:])
		raw, err := os.ReadFile(*inPath)
		if err != nil {
			fatal(err)
		}
		dec, err := keystore.DecryptMnemonic(raw, secrets.NewSecretString(*passStr))
		if err != nil {
			fatal(err)
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"mnemonic": dec.Expose()})

	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

