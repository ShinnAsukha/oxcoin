package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	// CoinbaseMaturity is the OXCoin/Bitcoin consensus maturity depth in blocks.
	CoinbaseMaturity int64 = 100
)

type BlockStatus string

const (
	StatusPending   BlockStatus = "Pending"
	StatusConfirmed BlockStatus = "Confirmed"
	StatusOrphaned  BlockStatus = "Orphaned"
)

// ShareRecord represents a single validated share in the PPLNS window.
type ShareRecord struct {
	ShareID    string    `json:"share_id"`
	Worker     string    `json:"worker"`
	JobID      string    `json:"job_id"`
	Difficulty uint64    `json:"difficulty"`
	AcceptedAt time.Time `json:"accepted_at"`
}

// BlockRecord represents a mined block and its PPLNS reward distribution.
type BlockRecord struct {
	BlockHash   string           `json:"block_hash"`
	Height      int64            `json:"height"`
	RewardSats  int64            `json:"reward_sats"`
	PoolFeeSats int64            `json:"pool_fee_sats"`
	Finder      string           `json:"finder"`
	Status      BlockStatus      `json:"status"`
	MinerShares map[string]int64 `json:"miner_shares"` // worker -> credited satoshis
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// LedgerLeg is one debit or credit line in a double-entry journal entry.
type LedgerLeg struct {
	Account string `json:"account"`
	Debit   int64  `json:"debit"`
	Credit  int64  `json:"credit"`
}

// JournalEntry is an immutable, balanced double-entry accounting record.
type JournalEntry struct {
	EntryID   string      `json:"entry_id"`
	EventType string      `json:"event_type"` // BLOCK_PENDING, BLOCK_CONFIRMED, BLOCK_ORPHANED
	BlockHash string      `json:"block_hash"`
	CreatedAt time.Time   `json:"created_at"`
	Legs      []LedgerLeg `json:"legs"`
}

// WorkerBalance summarizes pending and available integer satoshi balances.
// Note: Payout private keys are NEVER stored in the mining pool service.
type WorkerBalance struct {
	Worker        string `json:"worker"`
	PayoutAddress string `json:"payout_address,omitempty"`
	PendingSats   int64  `json:"pending_sats"`
	AvailableSats int64  `json:"available_sats"`
}

type persistedState struct {
	PPLNSWindow int                      `json:"pplns_window"`
	FeeBps      int64                    `json:"fee_bps"`
	Shares      []ShareRecord            `json:"shares"`
	Blocks      map[string]*BlockRecord  `json:"blocks"`
	Journal     []JournalEntry           `json:"journal"`
	Balances    map[string]int64         `json:"balances"` // account -> net balance (credit - debit)
	Workers     map[string]string        `json:"workers"`  // worker -> public payout address only
}

// Engine is a thread-safe, JSON-persisted PPLNS & double-entry satoshi ledger.
type Engine struct {
	mu          sync.RWMutex
	storagePath string
	pplnsWindow int
	feeBps      int64
	shares      []ShareRecord
	seenShares  map[string]struct{}
	blocks      map[string]*BlockRecord
	journal     []JournalEntry
	balances    map[string]int64
	workers     map[string]string
}

// NewEngine creates or loads a PPLNS ledger engine.
// pplnsWindow is the max number of recent shares N used for PPLNS.
// feeBps is the pool fee in basis points (e.g. 100 = 1.00%, 0 = 0%).
func NewEngine(storagePath string, pplnsWindow int, feeBps int64) (*Engine, error) {
	if pplnsWindow <= 0 {
		return nil, errors.New("pplnsWindow must be > 0")
	}
	if feeBps < 0 || feeBps > 10000 {
		return nil, errors.New("feeBps must be between 0 and 10000")
	}
	e := &Engine{
		storagePath: storagePath,
		pplnsWindow: pplnsWindow,
		feeBps:      feeBps,
		seenShares:  make(map[string]struct{}),
		blocks:      make(map[string]*BlockRecord),
		balances:    make(map[string]int64),
		workers:     make(map[string]string),
	}
	if storagePath != "" {
		if err := e.load(); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// RegisterWorkerPayoutAddress stores only a public payout address for a worker (never private keys).
func (e *Engine) RegisterWorkerPayoutAddress(worker, payoutAddress string) error {
	if worker == "" || payoutAddress == "" {
		return errors.New("worker and payoutAddress are required")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.workers[worker] = payoutAddress
	return e.saveLocked()
}

// RecordShare records a validated share idempotently by ShareID.
// Returns (inserted=true, nil) if newly recorded, or (inserted=false, nil) if duplicate.
func (e *Engine) RecordShare(shareID, worker, jobID string, difficulty uint64) (bool, error) {
	if shareID == "" || worker == "" {
		return false, errors.New("share_id and worker are required")
	}
	if difficulty == 0 {
		difficulty = 1
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.seenShares[shareID]; exists {
		return false, nil
	}
	e.seenShares[shareID] = struct{}{}
	e.shares = append(e.shares, ShareRecord{
		ShareID:    shareID,
		Worker:     worker,
		JobID:      jobID,
		Difficulty: difficulty,
		AcceptedAt: time.Now().UTC(),
	})

	// Keep bounded window (+ some buffer) while preserving idempotency set
	if len(e.shares) > e.pplnsWindow*2 {
		e.shares = append([]ShareRecord(nil), e.shares[len(e.shares)-e.pplnsWindow:]...)
	}

	if err := e.saveLocked(); err != nil {
		return false, err
	}
	return true, nil
}

// RecordBlock records a found block as Pending and distributes its reward across the last N shares
// using exact integer satoshi math and balanced double-entry accounting.
// Idempotent by blockHash.
func (e *Engine) RecordBlock(blockHash string, height int64, rewardSats int64, finder string) (*BlockRecord, bool, error) {
	if blockHash == "" || height < 0 || rewardSats <= 0 {
		return nil, false, errors.New("invalid block parameters")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if existing, exists := e.blocks[blockHash]; exists {
		cp := *existing
		return &cp, false, nil
	}

	// Compute PPLNS weights over the last N shares
	start := 0
	if len(e.shares) > e.pplnsWindow {
		start = len(e.shares) - e.pplnsWindow
	}
	window := e.shares[start:]

	weights := make(map[string]uint64)
	var totalWeight uint64
	for _, s := range window {
		weights[s.Worker] += s.Difficulty
		totalWeight += s.Difficulty
	}

	// Fallback if block was found before any share was recorded in the window
	if totalWeight == 0 {
		if finder == "" {
			return nil, false, errors.New("no shares in PPLNS window and no finder specified")
		}
		weights[finder] = 1
		totalWeight = 1
	}

	poolFee := (rewardSats * e.feeBps) / 10000
	distributable := rewardSats - poolFee

	// Deterministic worker ordering for integer division & remainder assignment
	workerNames := make([]string, 0, len(weights))
	for w := range weights {
		workerNames = append(workerNames, w)
	}
	sort.Strings(workerNames)

	minerCredits := make(map[string]int64, len(workerNames))
	var distributed int64
	distBig := big.NewInt(distributable)
	totBig := new(big.Int).SetUint64(totalWeight)

	topWorker := workerNames[0]
	var topWeight uint64
	for _, w := range workerNames {
		wt := weights[w]
		if wt > topWeight {
			topWeight = wt
			topWorker = w
		}
		num := new(big.Int).Mul(distBig, new(big.Int).SetUint64(wt))
		credit := new(big.Int).Div(num, totBig).Int64()
		minerCredits[w] = credit
		distributed += credit
	}

	// Assign exact integer remainder to top-weight miner so totalCredits == distributable
	if rem := distributable - distributed; rem > 0 {
		minerCredits[topWorker] += rem
	}

	now := time.Now().UTC()
	rec := &BlockRecord{
		BlockHash:   blockHash,
		Height:      height,
		RewardSats:  rewardSats,
		PoolFeeSats: poolFee,
		Finder:      finder,
		Status:      StatusPending,
		MinerShares: minerCredits,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	e.blocks[blockHash] = rec

	// Post balanced double-entry journal entry:
	// Debit: coinbase_pending:<blockHash> = rewardSats
	// Credit: miner_pending:<worker> = credit_i, pool_fee_pending = poolFee
	legs := make([]LedgerLeg, 0, 2+len(workerNames))
	legs = append(legs, LedgerLeg{
		Account: "coinbase_pending:" + blockHash,
		Debit:   rewardSats,
		Credit:  0,
	})
	for _, w := range workerNames {
		c := minerCredits[w]
		if c > 0 {
			legs = append(legs, LedgerLeg{
				Account: "miner_pending:" + w,
				Debit:   0,
				Credit:  c,
			})
		}
	}
	if poolFee > 0 {
		legs = append(legs, LedgerLeg{
			Account: "pool_fee_pending",
			Debit:   0,
			Credit:  poolFee,
		})
	}

	if err := e.postJournalLocked("BLOCK_PENDING", blockHash, legs); err != nil {
		return nil, false, err
	}
	if err := e.saveLocked(); err != nil {
		return nil, false, err
	}

	cp := *rec
	return &cp, true, nil
}

// UpdateChainTip reconciles all Pending blocks against the canonical chain:
// - If canonical hash at block.Height != block.BlockHash -> Orphaned (reverses pending credits).
// - Else if currentHeight - block.Height >= CoinbaseMaturity (100) -> Confirmed (moves pending -> available).
func (e *Engine) UpdateChainTip(currentHeight int64, getBlockHash func(height int64) (string, error)) (confirmed []string, orphaned []string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	hashes := make([]string, 0, len(e.blocks))
	for h := range e.blocks {
		hashes = append(hashes, h)
	}
	sort.Strings(hashes)

	changed := false
	for _, bHash := range hashes {
		blk := e.blocks[bHash]
		if blk.Status != StatusPending {
			continue
		}
		if currentHeight < blk.Height {
			// Chain tip is below this block's height (reorged away)
			if err := e.orphanBlockLocked(blk); err != nil {
				return confirmed, orphaned, err
			}
			orphaned = append(orphaned, blk.BlockHash)
			changed = true
			continue
		}

		canonicalHash, gErr := getBlockHash(blk.Height)
		if gErr != nil {
			return confirmed, orphaned, gErr
		}
		if canonicalHash != blk.BlockHash {
			if err := e.orphanBlockLocked(blk); err != nil {
				return confirmed, orphaned, err
			}
			orphaned = append(orphaned, blk.BlockHash)
			changed = true
			continue
		}

		if currentHeight-blk.Height >= CoinbaseMaturity {
			if err := e.confirmBlockLocked(blk); err != nil {
				return confirmed, orphaned, err
			}
			confirmed = append(confirmed, blk.BlockHash)
			changed = true
		}
	}

	if changed {
		if err := e.saveLocked(); err != nil {
			return confirmed, orphaned, err
		}
	}
	return confirmed, orphaned, nil
}

func (e *Engine) confirmBlockLocked(blk *BlockRecord) error {
	workerNames := make([]string, 0, len(blk.MinerShares))
	for w := range blk.MinerShares {
		workerNames = append(workerNames, w)
	}
	sort.Strings(workerNames)

	var legs []LedgerLeg
	for _, w := range workerNames {
		c := blk.MinerShares[w]
		if c > 0 {
			legs = append(legs,
				LedgerLeg{Account: "miner_pending:" + w, Debit: c, Credit: 0},
				LedgerLeg{Account: "miner_available:" + w, Debit: 0, Credit: c},
			)
		}
	}
	if blk.PoolFeeSats > 0 {
		legs = append(legs,
			LedgerLeg{Account: "pool_fee_pending", Debit: blk.PoolFeeSats, Credit: 0},
			LedgerLeg{Account: "pool_fee_available", Debit: 0, Credit: blk.PoolFeeSats},
		)
	}
	legs = append(legs,
		LedgerLeg{Account: "coinbase_confirmed:" + blk.BlockHash, Debit: blk.RewardSats, Credit: 0},
		LedgerLeg{Account: "coinbase_pending:" + blk.BlockHash, Debit: 0, Credit: blk.RewardSats},
	)

	if err := e.postJournalLocked("BLOCK_CONFIRMED", blk.BlockHash, legs); err != nil {
		return err
	}
	blk.Status = StatusConfirmed
	blk.UpdatedAt = time.Now().UTC()
	return nil
}

func (e *Engine) orphanBlockLocked(blk *BlockRecord) error {
	workerNames := make([]string, 0, len(blk.MinerShares))
	for w := range blk.MinerShares {
		workerNames = append(workerNames, w)
	}
	sort.Strings(workerNames)

	var legs []LedgerLeg
	for _, w := range workerNames {
		c := blk.MinerShares[w]
		if c > 0 {
			legs = append(legs, LedgerLeg{Account: "miner_pending:" + w, Debit: c, Credit: 0})
		}
	}
	if blk.PoolFeeSats > 0 {
		legs = append(legs, LedgerLeg{Account: "pool_fee_pending", Debit: blk.PoolFeeSats, Credit: 0})
	}
	legs = append(legs, LedgerLeg{
		Account: "coinbase_pending:" + blk.BlockHash,
		Debit:   0,
		Credit:  blk.RewardSats,
	})

	if err := e.postJournalLocked("BLOCK_ORPHANED", blk.BlockHash, legs); err != nil {
		return err
	}
	blk.Status = StatusOrphaned
	blk.UpdatedAt = time.Now().UTC()
	return nil
}

func (e *Engine) postJournalLocked(eventType, blockHash string, legs []LedgerLeg) error {
	var totalDebit, totalCredit int64
	for _, leg := range legs {
		if leg.Debit < 0 || leg.Credit < 0 {
			return errors.New("negative ledger amount")
		}
		totalDebit += leg.Debit
		totalCredit += leg.Credit
	}
	if totalDebit != totalCredit {
		return fmt.Errorf("unbalanced journal entry %s: debit=%d credit=%d", eventType, totalDebit, totalCredit)
	}
	for _, leg := range legs {
		e.balances[leg.Account] += leg.Credit - leg.Debit
	}
	e.journal = append(e.journal, JournalEntry{
		EntryID:   fmt.Sprintf("je-%d", len(e.journal)+1),
		EventType: eventType,
		BlockHash: blockHash,
		CreatedAt: time.Now().UTC(),
		Legs:      legs,
	})
	return nil
}

// GetWorkerBalance returns pending and available integer satoshi balances for a worker.
func (e *Engine) GetWorkerBalance(worker string) WorkerBalance {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return WorkerBalance{
		Worker:        worker,
		PayoutAddress: e.workers[worker],
		PendingSats:   e.balances["miner_pending:"+worker],
		AvailableSats: e.balances["miner_available:"+worker],
	}
}

// GetPoolFeeBalance returns (pendingSats, availableSats) for the pool fee account.
func (e *Engine) GetPoolFeeBalance() (int64, int64) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.balances["pool_fee_pending"], e.balances["pool_fee_available"]
}

// GetBlock returns a copy of a BlockRecord by hash.
func (e *Engine) GetBlock(blockHash string) (*BlockRecord, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	blk, ok := e.blocks[blockHash]
	if !ok {
		return nil, false
	}
	cp := *blk
	return &cp, true
}

// JournalEntries returns a copy of all double-entry journal entries.
func (e *Engine) JournalEntries() []JournalEntry {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]JournalEntry, len(e.journal))
	copy(out, e.journal)
	return out
}

// VerifyTrialBalance verifies that across all accounts, sum(balances) == 0
// and every journal entry has sum(debits) == sum(credits).
func (e *Engine) VerifyTrialBalance() error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var net int64
	for _, bal := range e.balances {
		net += bal
	}
	if net != 0 {
		return fmt.Errorf("trial balance non-zero: %d", net)
	}
	for _, je := range e.journal {
		var d, c int64
		for _, leg := range je.Legs {
			d += leg.Debit
			c += leg.Credit
		}
		if d != c {
			return fmt.Errorf("journal %s unbalanced: debit=%d credit=%d", je.EntryID, d, c)
		}
	}
	return nil
}

// ShareCount returns the number of shares currently in the PPLNS buffer.
func (e *Engine) ShareCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.shares)
}

func (e *Engine) saveLocked() error {
	if e.storagePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(e.storagePath), 0o755); err != nil {
		return err
	}
	st := persistedState{
		PPLNSWindow: e.pplnsWindow,
		FeeBps:      e.feeBps,
		Shares:      e.shares,
		Blocks:      e.blocks,
		Journal:     e.journal,
		Balances:    e.balances,
		Workers:     e.workers,
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := e.storagePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, e.storagePath)
}

func (e *Engine) load() error {
	data, err := os.ReadFile(e.storagePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	e.shares = st.Shares
	for _, s := range st.Shares {
		e.seenShares[s.ShareID] = struct{}{}
	}
	if st.Blocks != nil {
		e.blocks = st.Blocks
	}
	e.journal = st.Journal
	if st.Balances != nil {
		e.balances = st.Balances
	}
	if st.Workers != nil {
		e.workers = st.Workers
	}
	return nil
}

