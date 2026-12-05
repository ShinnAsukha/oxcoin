module github.com/oxcoin/wallet-desktop

go 1.27.4

require github.com/oxcoin/wallet-core v0.0.0

require (
	github.com/btcsuite/btcd/btcec/v2 v2.5.1 // indirect
	github.com/decred/dcrd/dcrec/secp256k1/v4 v4.4.1 // indirect
	github.com/tyler-smith/go-bip39 v1.1.0 // indirect
	golang.org/x/crypto v0.59.0 // indirect
)

replace github.com/oxcoin/wallet-core => ../wallet-core
