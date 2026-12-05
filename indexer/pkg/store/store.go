package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/oxcoin/indexer/pkg/rpc"
)

var (
	ErrBlockNotFound = errors.New("indexer: block not found")
	ErrTxNotFound    = errors.New("indexer: transaction not found")
	ErrReorgMismatch = errors.New("indexer: previous block hash mismatch")
)

// Outpoint identifies a transaction output.
type Outpoint struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
}

// UTXO represents an unspent output tracked by the indexer.
type UTXO struct {
	TxID       string `json:"txid"`
	Vout       uint32 `json:"vout"`
	Address    string `json:"address"`
	AmountSat  int64  `json:"amount_sat"`
	Height     int64  `json:"height"`
	IsCoinbase bool   `json:"is_coinbase"`
}

// IndexedBlock stores block metadata and rollback undo records.
type IndexedBlock struct {
	Hash              string   `json:"hash"`
	Height            int64    `json:"height"`
	Time              int64    `json:"time"`
	PreviousBlockHash string   `json:"previous_block_hash"`
	TxIDs             []string `json:"txids"`
	createdOutpoints  []Outpoint
	spentUTXOs        []UTXO
}

// IndexedTx stores transaction metadata.
type IndexedTx struct {
	TxID       string `json:"txid"`
	BlockHash  string `json:"block_hash"`
	Height     int64  `json:"height"`
	IsCoinbase bool   `json:"is_coinbase"`
	TotalOut   int64  `json:"total_out_sat"`
}

// AddressSummary summarizes an address's indexed UTXO balance and transactions.
type AddressSummary struct {
	Address    string   `json:"address"`
	BalanceSat int64    `json:"balance_sat"`
	UTXOCount  int      `json:"utxo_count"`
	UTXOs      []UTXO   `json:"utxos"`
	TxIDs      []string `json:"txids"`
}

// Status reports the current indexer tip and reorg counter.
type Status struct {
	TipHeight  int64  `json:"tip_height"`
	TipHash    string `json:"tip_hash"`
	BlockCount int    `json:"block_count"`
	TxCount    int    `json:"tx_count"`
	UTXOCount  int    `json:"utxo_count"`
	ReorgCount uint64 `json:"reorg_count"`
}

// Store is an in-memory reorg-aware blockchain index.
type Store struct {
	mu           sync.RWMutex
	tipHeight    int64
	blocksByH    map[int64]*IndexedBlock
	blocksByHash map[string]*IndexedBlock
	txs          map[string]*IndexedTx
	utxos        map[Outpoint]UTXO
	addrUTXOs    map[string]map[Outpoint]struct{}
	addrTxs      map[string]map[string]struct{}
	reorgCount   uint64
}

// NewStore creates an empty blockchain index starting before genesis (-1).
func NewStore() *Store {
	return &Store{
		tipHeight:    -1,
		blocksByH:    make(map[int64]*IndexedBlock),
		blocksByHash: make(map[string]*IndexedBlock),
		txs:          make(map[string]*IndexedTx),
		utxos:        make(map[Outpoint]UTXO),
		addrUTXOs:    make(map[string]map[Outpoint]struct{}),
		addrTxs:      make(map[string]map[string]struct{}),
	}
}

// ApplyBlock indexes a block at blk.Height. If blk.Height == tipHeight+1 and
// PreviousBlockHash does not match the current tip, it returns ErrReorgMismatch.
func (s *Store) ApplyBlock(blk *rpc.BlockVerbose) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if blk == nil {
		return errors.New("indexer: nil block")
	}
	if blk.Height != s.tipHeight+1 {
		return fmt.Errorf("indexer: expected height %d, got %d", s.tipHeight+1, blk.Height)
	}
	if s.tipHeight >= 0 {
		tip := s.blocksByH[s.tipHeight]
		if tip.Hash != blk.PreviousBlockHash {
			return fmt.Errorf("%w: tip=%s prev=%s", ErrReorgMismatch, tip.Hash, blk.PreviousBlockHash)
		}
	}

	ib := &IndexedBlock{
		Hash:              blk.Hash,
		Height:            blk.Height,
		Time:              blk.Time,
		PreviousBlockHash: blk.PreviousBlockHash,
		TxIDs:             make([]string, 0, len(blk.Tx)),
	}

	for _, tx := range blk.Tx {
		ib.TxIDs = append(ib.TxIDs, tx.TxID)
		isCB := len(tx.Vin) > 0 && tx.Vin[0].Coinbase != ""

		if !isCB {
			for _, in := range tx.Vin {
				op := Outpoint{TxID: in.TxID, Vout: in.Vout}
				if spent, ok := s.utxos[op]; ok {
					ib.spentUTXOs = append(ib.spentUTXOs, spent)
					if s.addrTxs[spent.Address] == nil {
						s.addrTxs[spent.Address] = make(map[string]struct{})
					}
					s.addrTxs[spent.Address][tx.TxID] = struct{}{}
					delete(s.utxos, op)
					if set, exists := s.addrUTXOs[spent.Address]; exists {
						delete(set, op)
						if len(set) == 0 {
							delete(s.addrUTXOs, spent.Address)
						}
					}
				}
			}
		}

		var totalOut int64
		for _, out := range tx.Vout {
			amt := rpc.CoinToSatoshis(out.Value)
			totalOut += amt
			// Genesis coinbase (height 0) is unspendable in Bitcoin Core / OXCoin
			if blk.Height == 0 && isCB {
				continue
			}
			if out.ScriptPubKey.Address == "" || amt <= 0 {
				continue
			}
			op := Outpoint{TxID: tx.TxID, Vout: out.N}
			u := UTXO{
				TxID:       tx.TxID,
				Vout:       out.N,
				Address:    out.ScriptPubKey.Address,
				AmountSat:  amt,
				Height:     blk.Height,
				IsCoinbase: isCB,
			}
			s.utxos[op] = u
			if s.addrUTXOs[u.Address] == nil {
				s.addrUTXOs[u.Address] = make(map[Outpoint]struct{})
			}
			s.addrUTXOs[u.Address][op] = struct{}{}
			if s.addrTxs[u.Address] == nil {
				s.addrTxs[u.Address] = make(map[string]struct{})
			}
			s.addrTxs[u.Address][tx.TxID] = struct{}{}
			ib.createdOutpoints = append(ib.createdOutpoints, op)
		}

		s.txs[tx.TxID] = &IndexedTx{
			TxID:       tx.TxID,
			BlockHash:  blk.Hash,
			Height:     blk.Height,
			IsCoinbase: isCB,
			TotalOut:   totalOut,
		}
	}

	s.blocksByH[blk.Height] = ib
	s.blocksByHash[blk.Hash] = ib
	s.tipHeight = blk.Height
	return nil
}

// RollbackTip reverts the current tip block, restoring spent UTXOs and removing created ones.
func (s *Store) RollbackTip() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.tipHeight < 0 {
		return errors.New("indexer: cannot rollback empty store")
	}
	ib := s.blocksByH[s.tipHeight]

	// Remove UTXOs created in this block
	for _, op := range ib.createdOutpoints {
		if u, ok := s.utxos[op]; ok {
			delete(s.utxos, op)
			if set, exists := s.addrUTXOs[u.Address]; exists {
				delete(set, op)
				if len(set) == 0 {
					delete(s.addrUTXOs, u.Address)
				}
			}
		}
	}

	// Restore UTXOs spent in this block
	for _, u := range ib.spentUTXOs {
		op := Outpoint{TxID: u.TxID, Vout: u.Vout}
		s.utxos[op] = u
		if s.addrUTXOs[u.Address] == nil {
			s.addrUTXOs[u.Address] = make(map[Outpoint]struct{})
		}
		s.addrUTXOs[u.Address][op] = struct{}{}
	}

	for _, txid := range ib.TxIDs {
		delete(s.txs, txid)
	}
	delete(s.blocksByH, s.tipHeight)
	delete(s.blocksByHash, ib.Hash)
	s.tipHeight--
	s.reorgCount++
	return nil
}

// SyncToTip synchronizes the index up to the node's current tip, handling reorgs automatically.
func (s *Store) SyncToTip(ctx context.Context, client *rpc.Client) error {
	chainHeight, err := client.GetBlockCount(ctx)
	if err != nil {
		return err
	}

	// Detect reorg if our tip hash no longer matches the node's active chain at tipHeight.
	for {
		s.mu.RLock()
		th := s.tipHeight
		var localHash string
		if th >= 0 {
			localHash = s.blocksByH[th].Hash
		}
		s.mu.RUnlock()

		if th < 0 {
			break
		}
		if th > chainHeight {
			if err := s.RollbackTip(); err != nil {
				return err
			}
			continue
		}
		nodeHash, err := client.GetBlockHash(ctx, th)
		if err != nil {
			return err
		}
		if nodeHash == localHash {
			break
		}
		if err := s.RollbackTip(); err != nil {
			return err
		}
	}

	for {
		s.mu.RLock()
		nextH := s.tipHeight + 1
		s.mu.RUnlock()

		if nextH > chainHeight {
			break
		}
		hash, err := client.GetBlockHash(ctx, nextH)
		if err != nil {
			return err
		}
		blk, err := client.GetBlockVerbose(ctx, hash)
		if err != nil {
			return err
		}
		if err := s.ApplyBlock(blk); err != nil {
			if errors.Is(err, ErrReorgMismatch) {
				if rbErr := s.RollbackTip(); rbErr != nil {
					return rbErr
				}
				continue
			}
			return err
		}
	}
	return nil
}

func (s *Store) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tipHash := ""
	if s.tipHeight >= 0 {
		tipHash = s.blocksByH[s.tipHeight].Hash
	}
	return Status{
		TipHeight:  s.tipHeight,
		TipHash:    tipHash,
		BlockCount: len(s.blocksByH),
		TxCount:    len(s.txs),
		UTXOCount:  len(s.utxos),
		ReorgCount: s.reorgCount,
	}
}

func (s *Store) GetBlockByHeight(height int64) (*IndexedBlock, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.blocksByH[height]
	if !ok {
		return nil, ErrBlockNotFound
	}
	return b, nil
}

func (s *Store) GetBlockByHash(hash string) (*IndexedBlock, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.blocksByHash[hash]
	if !ok {
		return nil, ErrBlockNotFound
	}
	return b, nil
}

func (s *Store) GetTx(txid string) (*IndexedTx, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tx, ok := s.txs[txid]
	if !ok {
		return nil, ErrTxNotFound
	}
	return tx, nil
}

func (s *Store) GetAddressSummary(addr string) AddressSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ops := s.addrUTXOs[addr]
	utxos := make([]UTXO, 0, len(ops))
	var bal int64
	for op := range ops {
		if u, ok := s.utxos[op]; ok {
			utxos = append(utxos, u)
			bal += u.AmountSat
		}
	}
	sort.Slice(utxos, func(i, j int) bool {
		if utxos[i].Height != utxos[j].Height {
			return utxos[i].Height < utxos[j].Height
		}
		if utxos[i].TxID != utxos[j].TxID {
			return utxos[i].TxID < utxos[j].TxID
		}
		return utxos[i].Vout < utxos[j].Vout
	})
	txSet := s.addrTxs[addr]
	txids := make([]string, 0, len(txSet))
	for txid := range txSet {
		if _, exists := s.txs[txid]; exists {
			txids = append(txids, txid)
		}
	}
	sort.Strings(txids)
	return AddressSummary{
		Address:    addr,
		BalanceSat: bal,
		UTXOCount:  len(utxos),
		UTXOs:      utxos,
		TxIDs:      txids,
	}
}

// GetRecentBlocks returns up to `limit` most recent indexed blocks (newest first).
func (s *Store) GetRecentBlocks(limit int) []*IndexedBlock {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	out := make([]*IndexedBlock, 0, limit)
	for h := s.tipHeight; h >= 0 && len(out) < limit; h-- {
		if b, ok := s.blocksByH[h]; ok {
			out = append(out, b)
		}
	}
	return out
}

type snapshotFile struct {
	TipHeight  int64           `json:"tip_height"`
	ReorgCount uint64          `json:"reorg_count"`
	Blocks     []*IndexedBlock `json:"blocks"`
	Txs        []*IndexedTx    `json:"txs"`
	UTXOs      []UTXO          `json:"utxos"`
	AddrTxs    map[string][]string `json:"addr_txs,omitempty"`
}

// SaveSnapshot atomically persists the indexed state to disk.
func (s *Store) SaveSnapshot(path string) error {
	if path == "" {
		return nil
	}
	s.mu.RLock()
	snap := snapshotFile{
		TipHeight:  s.tipHeight,
		ReorgCount: s.reorgCount,
		Blocks:     make([]*IndexedBlock, 0, len(s.blocksByH)),
		Txs:        make([]*IndexedTx, 0, len(s.txs)),
		UTXOs:      make([]UTXO, 0, len(s.utxos)),
		AddrTxs:    make(map[string][]string, len(s.addrTxs)),
	}
	for h := int64(0); h <= s.tipHeight; h++ {
		if b, ok := s.blocksByH[h]; ok {
			snap.Blocks = append(snap.Blocks, b)
		}
	}
	for _, t := range s.txs {
		snap.Txs = append(snap.Txs, t)
	}
	for _, u := range s.utxos {
		snap.UTXOs = append(snap.UTXOs, u)
	}
	for addr, set := range s.addrTxs {
		list := make([]string, 0, len(set))
		for id := range set {
			list = append(list, id)
		}
		snap.AddrTxs[addr] = list
	}
	s.mu.RUnlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadSnapshot restores indexed state from a snapshot file if it exists.
func (s *Store) LoadSnapshot(path string) error {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var snap snapshotFile
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tipHeight = snap.TipHeight
	s.reorgCount = snap.ReorgCount
	s.blocksByH = make(map[int64]*IndexedBlock, len(snap.Blocks))
	s.blocksByHash = make(map[string]*IndexedBlock, len(snap.Blocks))
	for _, b := range snap.Blocks {
		s.blocksByH[b.Height] = b
		s.blocksByHash[b.Hash] = b
	}
	s.txs = make(map[string]*IndexedTx, len(snap.Txs))
	for _, t := range snap.Txs {
		s.txs[t.TxID] = t
	}
	s.utxos = make(map[Outpoint]UTXO, len(snap.UTXOs))
	s.addrUTXOs = make(map[string]map[Outpoint]struct{})
	for _, u := range snap.UTXOs {
		op := Outpoint{TxID: u.TxID, Vout: u.Vout}
		s.utxos[op] = u
		if s.addrUTXOs[u.Address] == nil {
			s.addrUTXOs[u.Address] = make(map[Outpoint]struct{})
		}
		s.addrUTXOs[u.Address][op] = struct{}{}
	}
	s.addrTxs = make(map[string]map[string]struct{}, len(snap.AddrTxs))
	for addr, list := range snap.AddrTxs {
		set := make(map[string]struct{}, len(list))
		for _, id := range list {
			set[id] = struct{}{}
		}
		s.addrTxs[addr] = set
	}
	return nil
}
