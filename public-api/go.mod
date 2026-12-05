module github.com/oxcoin/public-api

go 1.27.4

require (
	github.com/oxcoin/indexer v0.0.0
	github.com/oxcoin/wallet-core v0.0.0
)

replace (
	github.com/oxcoin/indexer => ../indexer
	github.com/oxcoin/wallet-core => ../wallet-core
)

