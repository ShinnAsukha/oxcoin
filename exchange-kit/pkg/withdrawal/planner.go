package withdrawal

import (
	"errors"
	"sync"

	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/psbt"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

var ErrEmptyRequestID = errors.New("withdrawal: idempotency request_id is required")

// Plan represents an idempotent, unsigned PSBT withdrawal plan (zero private keys).
type Plan struct {
	RequestID  string `json:"request_id"`
	ToAddress  string `json:"to_address"`
	AmountSat  int64  `json:"amount_sat"`
	FeeSat     int64  `json:"fee_sat"`
	PSBTBase64 string `json:"psbt_base64"`
}

// Planner prepares idempotent unsigned PSBT withdrawals for external/offline signing.
type Planner struct {
	mu    sync.Mutex
	net   network.Network
	plans map[string]*Plan
}

func NewPlanner(net network.Network) *Planner {
	return &Planner{
		net:   net,
		plans: make(map[string]*Plan),
	}
}

// PrepareUnsignedPSBT creates (or returns cached idempotent) unsigned PSBT for offline signer approval.
func (p *Planner) PrepareUnsignedPSBT(
	requestID string,
	utxos []tx.UTXO,
	toAddr string,
	amountSat int64,
	changeAddr string,
	feeRateSatPerVB int64,
) (*Plan, error) {
	if requestID == "" {
		return nil, ErrEmptyRequestID
	}
	p.mu.Lock()
	if existing, ok := p.plans[requestID]; ok {
		p.mu.Unlock()
		return existing, nil
	}
	p.mu.Unlock()

	pkt, fee, err := psbt.CreateP2WPKH(p.net, utxos, toAddr, amountSat, changeAddr, feeRateSatPerVB)
	if err != nil {
		return nil, err
	}
	b64, err := pkt.EncodeBase64()
	if err != nil {
		return nil, err
	}

	plan := &Plan{
		RequestID:  requestID,
		ToAddress:  toAddr,
		AmountSat:  amountSat,
		FeeSat:     fee,
		PSBTBase64: b64,
	}
	p.mu.Lock()
	p.plans[requestID] = plan
	p.mu.Unlock()
	return plan, nil
}

