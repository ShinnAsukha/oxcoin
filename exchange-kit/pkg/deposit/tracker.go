package deposit

import (
	"errors"
	"fmt"
	"sync"

	"github.com/oxcoin/wallet-core/pkg/network"
)

var (
	ErrDuplicateOutpoint = errors.New("deposit: outpoint txid:vout already recorded")
	ErrDustDeposit       = errors.New("deposit: amount below dust threshold")
)

const DustThresholdSat int64 = 546

// Outpoint uniquely identifies a deposit UTXO (txid + vout).
type Outpoint struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
}

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusConfirmed Status = "CONFIRMED"
	StatusReorged   Status = "REORGED"
)

// Record tracks an observed deposit output for an exchange user.
type Record struct {
	Outpoint      Outpoint `json:"outpoint"`
	UserID        string   `json:"user_id"`
	Address       string   `json:"address"`
	AmountSat     int64    `json:"amount_sat"`
	BlockHeight   int64    `json:"block_height"`
	BlockHash     string   `json:"block_hash"`
	Confirmations int64    `json:"confirmations"`
	Status        Status   `json:"status"`
}

// Tracker is a reorg-aware, idempotent deposit tracker for OXCoin exchanges.
type Tracker struct {
	mu               sync.Mutex
	net              network.Network
	minConfirmations int64
	records          map[Outpoint]*Record
}

// NewTracker creates a deposit tracker for the given OXCoin network (default testnet for integration).
func NewTracker(net network.Network, minConfirmations int64) *Tracker {
	if minConfirmations < 1 {
		minConfirmations = 6
	}
	return &Tracker{
		net:              net,
		minConfirmations: minConfirmations,
		records:          make(map[Outpoint]*Record),
	}
}

// ObserveOutput records a deposit output uniquely identified by txid:vout.
func (t *Tracker) ObserveOutput(userID, addr, txid string, vout uint32, amountSat, blockHeight int64, blockHash string, currentTip int64) (*Record, error) {
	if err := network.ValidateAddress(addr, t.net); err != nil {
		return nil, err
	}
	if amountSat < DustThresholdSat {
		return nil, ErrDustDeposit
	}
	op := Outpoint{TxID: txid, Vout: vout}

	t.mu.Lock()
	defer t.mu.Unlock()
	if _, exists := t.records[op]; exists {
		return nil, fmt.Errorf("%w: %s:%d", ErrDuplicateOutpoint, txid, vout)
	}

	confs := int64(0)
	if blockHeight >= 0 && currentTip >= blockHeight {
		confs = currentTip - blockHeight + 1
	}
	status := StatusPending
	if confs >= t.minConfirmations {
		status = StatusConfirmed
	}

	rec := &Record{
		Outpoint:      op,
		UserID:        userID,
		Address:       addr,
		AmountSat:     amountSat,
		BlockHeight:   blockHeight,
		BlockHash:     blockHash,
		Confirmations: confs,
		Status:        status,
	}
	t.records[op] = rec
	return rec, nil
}

// HandleReorg marks deposits in orphaned blockHash as REORGED and recalculates confirmations at newTip.
func (t *Tracker) HandleReorg(orphanedBlockHash string, newTip int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, rec := range t.records {
		if rec.BlockHash == orphanedBlockHash {
			rec.Confirmations = 0
			rec.Status = StatusReorged
			continue
		}
		if rec.Status == StatusReorged {
			continue
		}
		if rec.BlockHeight >= 0 && newTip >= rec.BlockHeight {
			rec.Confirmations = newTip - rec.BlockHeight + 1
			if rec.Confirmations >= t.minConfirmations {
				rec.Status = StatusConfirmed
			} else {
				rec.Status = StatusPending
			}
		} else {
			rec.Confirmations = 0
			rec.Status = StatusPending
		}
	}
}

func (t *Tracker) Get(txid string, vout uint32) (*Record, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.records[Outpoint{TxID: txid, Vout: vout}]
	return r, ok
}

