package stratum

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oxcoin/mining-gateway/internal/pow"
	"github.com/oxcoin/mining-gateway/internal/rpc"
)

// BlockSource abstracts oxcoind RPC calls for testability.
type BlockSource interface {
	GetBlockTemplate(ctx context.Context) (*rpc.BlockTemplate, error)
	SubmitBlock(ctx context.Context, blockHex string) error
}

// ShareEvent is emitted when a valid share (and optionally a block) is accepted.
type ShareEvent struct {
	ShareID    string `json:"share_id"`
	Worker     string `json:"worker"`
	JobID      string `json:"job_id"`
	Height     int64  `json:"height"`
	Difficulty uint64 `json:"difficulty"`
	IsBlock    bool   `json:"is_block"`
	BlockHash  string `json:"block_hash,omitempty"`
	RewardSats int64  `json:"reward_sats,omitempty"`
}

// ShareSink receives valid shares and found blocks (e.g. forwarding to mining-pool).
type ShareSink interface {
	RecordShare(ctx context.Context, ev ShareEvent) error
}

// NoopShareSink is used when no pool sink is configured.
type NoopShareSink struct{}

func (NoopShareSink) RecordShare(context.Context, ShareEvent) error { return nil }

// Job represents an active or recent Stratum mining job.
type Job struct {
	ID                string
	Height            int64
	Version           uint32
	PrevHashDisplay   string
	StratumPrevHash   string
	InternalPrevHash  [32]byte
	Coinb1            []byte
	Coinb2            []byte
	MerkleBranches    [][32]byte
	MerkleBranchesHex []string
	NBits             uint32
	NBitsHex          string
	CurTime           uint32
	NTimeHex          string
	BlockTarget       *big.Int
	CoinbaseValue     int64
	HasWitness        bool
	TemplateTxs       [][]byte
	Stale             bool
	CreatedAt         time.Time
}

// Config configures the Stratum V1 server.
type Config struct {
	ListenAddr       string
	PayoutAddress    string
	ShareDiffNum     uint64 // Share difficulty numerator (e.g. 1)
	ShareDiffDen     uint64 // Share difficulty denominator (e.g. 1000 for regtest, 1 for diff=1)
	Extranonce2Size  int
	PollInterval     time.Duration
	MaxRecentJobs    int
}

// Server is a Stratum V1 TCP mining gateway.
type Server struct {
	cfg          Config
	source       BlockSource
	sink         ShareSink
	payoutScript []byte
	shareTarget  *big.Int

	mu            sync.RWMutex
	jobs          map[string]*Job
	jobOrder      []string
	currentJob    *Job
	seenShares    map[string]struct{}
	clients       map[*clientConn]struct{}
	listener      net.Listener
	jobSeq        atomic.Uint64
	extranonceSeq atomic.Uint32
	blocksFound   atomic.Uint64
	sharesValid   atomic.Uint64
}

type clientConn struct {
	conn        net.Conn
	encMu       sync.Mutex
	subscribed  bool
	authorized  bool
	worker      string
	extranonce1 string
}

type stratumRequest struct {
	ID     any             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type stratumResponse struct {
	ID     any `json:"id"`
	Result any `json:"result"`
	Error  any `json:"error"`
}

type stratumNotify struct {
	ID     any    `json:"id"`
	Method string `json:"method"`
	Params []any  `json:"params"`
}

// NewServer constructs a Stratum V1 server.
func NewServer(cfg Config, source BlockSource, sink ShareSink) (*Server, error) {
	if cfg.Extranonce2Size <= 0 {
		cfg.Extranonce2Size = 4
	}
	if cfg.ShareDiffNum == 0 {
		cfg.ShareDiffNum = 1
	}
	if cfg.ShareDiffDen == 0 {
		cfg.ShareDiffDen = 1
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.MaxRecentJobs <= 0 {
		cfg.MaxRecentJobs = 16
	}
	if sink == nil {
		sink = NoopShareSink{}
	}
	payoutScript, err := pow.AddressToScriptPubKey(cfg.PayoutAddress)
	if err != nil {
		return nil, fmt.Errorf("invalid payout address %q: %w", cfg.PayoutAddress, err)
	}
	return &Server{
		cfg:          cfg,
		source:       source,
		sink:         sink,
		payoutScript: payoutScript,
		shareTarget:  pow.DifficultyRatioTarget(cfg.ShareDiffNum, cfg.ShareDiffDen),
		jobs:         make(map[string]*Job),
		seenShares:   make(map[string]struct{}),
		clients:      make(map[*clientConn]struct{}),
	}, nil
}

// Stats returns valid share and found block counts.
func (s *Server) Stats() (shares uint64, blocks uint64) {
	return s.sharesValid.Load(), s.blocksFound.Load()
}

// Addr returns the bound TCP address (available after Start).
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// RefreshTemplate fetches a block template from oxcoind and updates the current job if needed.
func (s *Server) RefreshTemplate(ctx context.Context) error {
	tmpl, err := s.source.GetBlockTemplate(ctx)
	if err != nil {
		return err
	}
	job, isNewTip, changed, err := s.buildJobFromTemplate(tmpl)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	s.broadcastJob(job, isNewTip)
	return nil
}

func (s *Server) buildJobFromTemplate(tmpl *rpc.BlockTemplate) (*Job, bool, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentJob != nil &&
		s.currentJob.PrevHashDisplay == tmpl.PreviousBlockHash &&
		len(s.currentJob.TemplateTxs) == len(tmpl.Transactions) &&
		s.currentJob.Height == tmpl.Height {
		return s.currentJob, false, false, nil
	}

	isNewTip := s.currentJob == nil || s.currentJob.PrevHashDisplay != tmpl.PreviousBlockHash

	stratumPrev, err := pow.StratumPrevHash(tmpl.PreviousBlockHash)
	if err != nil {
		return nil, false, false, err
	}
	internalPrev, err := pow.InternalPrevHashFromStratum(stratumPrev)
	if err != nil {
		return nil, false, false, err
	}

	var witnessCommit []byte
	if tmpl.DefaultWitnessCommitment != "" {
		witnessCommit, err = hex.DecodeString(tmpl.DefaultWitnessCommitment)
		if err != nil {
			return nil, false, false, fmt.Errorf("invalid default_witness_commitment: %w", err)
		}
	}

	extranonceTotal := 4 + s.cfg.Extranonce2Size
	coinb1, coinb2 := pow.BuildCoinbaseParts(
		tmpl.Height,
		extranonceTotal,
		tmpl.CoinbaseValue,
		s.payoutScript,
		witnessCommit,
	)

	otherTxIDs := make([][32]byte, 0, len(tmpl.Transactions))
	txBytes := make([][]byte, 0, len(tmpl.Transactions))
	for _, tx := range tmpl.Transactions {
		idBytes, err := hex.DecodeString(tx.TxID)
		if err != nil || len(idBytes) != 32 {
			return nil, false, false, fmt.Errorf("invalid template txid: %s", tx.TxID)
		}
		var internalID [32]byte
		copy(internalID[:], pow.ReverseBytes(idBytes))
		otherTxIDs = append(otherTxIDs, internalID)

		rawTx, err := hex.DecodeString(tx.Data)
		if err != nil {
			return nil, false, false, fmt.Errorf("invalid template tx data: %w", err)
		}
		txBytes = append(txBytes, rawTx)
	}

	branches := pow.BuildMerkleBranches(otherTxIDs)
	branchesHex := make([]string, len(branches))
	for i, br := range branches {
		branchesHex[i] = hex.EncodeToString(br[:])
	}

	nbitsU64, err := strconv.ParseUint(tmpl.Bits, 16, 32)
	if err != nil {
		return nil, false, false, fmt.Errorf("invalid template bits %q: %w", tmpl.Bits, err)
	}
	nbits := uint32(nbitsU64)

	var blockTarget *big.Int
	if tmpl.Target != "" {
		tb, err := hex.DecodeString(tmpl.Target)
		if err == nil && len(tb) == 32 {
			blockTarget = new(big.Int).SetBytes(tb)
		}
	}
	if blockTarget == nil {
		blockTarget = pow.CompactToTarget(nbits)
	}

	if isNewTip {
		for _, old := range s.jobs {
			old.Stale = true
		}
		s.seenShares = make(map[string]struct{})
	}

	jobID := fmt.Sprintf("%x", s.jobSeq.Add(1))
	job := &Job{
		ID:                jobID,
		Height:            tmpl.Height,
		Version:           tmpl.Version,
		PrevHashDisplay:   tmpl.PreviousBlockHash,
		StratumPrevHash:   stratumPrev,
		InternalPrevHash:  internalPrev,
		Coinb1:            coinb1,
		Coinb2:            coinb2,
		MerkleBranches:    branches,
		MerkleBranchesHex: branchesHex,
		NBits:             nbits,
		NBitsHex:          fmt.Sprintf("%08x", nbits),
		CurTime:           tmpl.CurTime,
		NTimeHex:          fmt.Sprintf("%08x", tmpl.CurTime),
		BlockTarget:       blockTarget,
		CoinbaseValue:     tmpl.CoinbaseValue,
		HasWitness:        len(witnessCommit) > 0,
		TemplateTxs:       txBytes,
		CreatedAt:         time.Now().UTC(),
	}

	s.jobs[jobID] = job
	s.jobOrder = append(s.jobOrder, jobID)
	for len(s.jobOrder) > s.cfg.MaxRecentJobs {
		oldest := s.jobOrder[0]
		s.jobOrder = s.jobOrder[1:]
		delete(s.jobs, oldest)
	}
	s.currentJob = job
	return job, isNewTip, true, nil
}

// Start binds the TCP listener, performs an initial template fetch, and serves Stratum V1 clients.
func (s *Server) Start(ctx context.Context) error {
	if err := s.RefreshTemplate(ctx); err != nil {
		return fmt.Errorf("initial getblocktemplate: %w", err)
	}

	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.ListenAddr, err)
	}
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	go s.pollLoop(ctx)
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		cc := &clientConn{conn: conn}
		s.mu.Lock()
		s.clients[cc] = struct{}{}
		s.mu.Unlock()
		go s.handleClient(ctx, cc)
	}
}

func (s *Server) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.RefreshTemplate(ctx); err != nil {
				log.Printf("[stratum] template refresh error: %v", err)
			}
		}
	}
}

func (s *Server) handleClient(ctx context.Context, cc *clientConn) {
	defer func() {
		_ = cc.conn.Close()
		s.mu.Lock()
		delete(s.clients, cc)
		s.mu.Unlock()
	}()

	scanner := bufio.NewScanner(cc.conn)
	scanner.Buffer(make([]byte, 0, 16*1024), 64*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req stratumRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.sendJSON(cc, stratumResponse{ID: nil, Error: []any{20, "Malformed JSON", nil}})
			continue
		}
		s.dispatch(ctx, cc, req)
	}
}

func (s *Server) dispatch(ctx context.Context, cc *clientConn, req stratumRequest) {
	switch req.Method {
	case "mining.subscribe":
		en1 := fmt.Sprintf("%08x", s.extranonceSeq.Add(1))
		cc.extranonce1 = en1
		cc.subscribed = true
		result := []any{
			[][]string{
				{"mining.set_difficulty", "sub1"},
				{"mining.notify", "sub2"},
			},
			en1,
			s.cfg.Extranonce2Size,
		}
		s.sendJSON(cc, stratumResponse{ID: req.ID, Result: result, Error: nil})
		s.sendDifficulty(cc)
		s.mu.RLock()
		job := s.currentJob
		s.mu.RUnlock()
		if job != nil {
			s.sendNotify(cc, job, true)
		}

	case "mining.authorize":
		var params []string
		if err := json.Unmarshal(req.Params, &params); err != nil || len(params) < 1 || strings.TrimSpace(params[0]) == "" {
			s.sendJSON(cc, stratumResponse{ID: req.ID, Result: false, Error: []any{20, "Missing worker name", nil}})
			return
		}
		cc.worker = strings.TrimSpace(params[0])
		cc.authorized = true
		s.sendJSON(cc, stratumResponse{ID: req.ID, Result: true, Error: nil})

	case "mining.submit":
		if !cc.subscribed || !cc.authorized {
			s.sendJSON(cc, stratumResponse{ID: req.ID, Result: false, Error: []any{24, "Unauthorized worker", nil}})
			return
		}
		var params []string
		if err := json.Unmarshal(req.Params, &params); err != nil || len(params) < 5 {
			s.sendJSON(cc, stratumResponse{ID: req.ID, Result: false, Error: []any{20, "Invalid submit params", nil}})
			return
		}
		ok, errPayload := s.processShare(ctx, cc, params[0], params[1], params[2], params[3], params[4])
		s.sendJSON(cc, stratumResponse{ID: req.ID, Result: ok, Error: errPayload})

	default:
		s.sendJSON(cc, stratumResponse{ID: req.ID, Result: nil, Error: []any{20, "Unsupported method", nil}})
	}
}

func (s *Server) processShare(ctx context.Context, cc *clientConn, worker, jobID, en2Hex, ntimeHex, nonceHex string) (bool, any) {
	if len(en2Hex) != s.cfg.Extranonce2Size*2 || len(ntimeHex) != 8 || len(nonceHex) != 8 {
		return false, []any{20, "Invalid share parameters", nil}
	}
	en1Bytes, err1 := hex.DecodeString(cc.extranonce1)
	en2Bytes, err2 := hex.DecodeString(en2Hex)
	ntimeU64, err3 := strconv.ParseUint(ntimeHex, 16, 32)
	nonceU64, err4 := strconv.ParseUint(nonceHex, 16, 32)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return false, []any{20, "Invalid hex in share parameters", nil}
	}

	s.mu.Lock()
	job, exists := s.jobs[jobID]
	if !exists || job.Stale {
		s.mu.Unlock()
		return false, []any{21, "Job not found / stale", nil}
	}
	shareKey := fmt.Sprintf("%s:%s:%s:%s:%s", jobID, cc.extranonce1, strings.ToLower(en2Hex), strings.ToLower(ntimeHex), strings.ToLower(nonceHex))
	if _, dup := s.seenShares[shareKey]; dup {
		s.mu.Unlock()
		return false, []any{22, "Duplicate share", nil}
	}
	s.seenShares[shareKey] = struct{}{}
	s.mu.Unlock()

	// Reconstruct legacy coinbase transaction
	var legacyCoinbase bytes.Buffer
	legacyCoinbase.Write(job.Coinb1)
	legacyCoinbase.Write(en1Bytes)
	legacyCoinbase.Write(en2Bytes)
	legacyCoinbase.Write(job.Coinb2)

	coinbaseTxID := pow.SHA256d(legacyCoinbase.Bytes())
	merkleRoot := pow.ComputeMerkleRoot(coinbaseTxID, job.MerkleBranches)
	header := pow.BuildBlockHeader(job.Version, job.InternalPrevHash, merkleRoot, uint32(ntimeU64), job.NBits, uint32(nonceU64))
	powHash := pow.SHA256d(header[:])
	powInt := pow.HashToBigInt(powHash)

	if powInt.Cmp(s.shareTarget) > 0 {
		return false, []any{23, "Low difficulty share", nil}
	}

	s.sharesValid.Add(1)
	isBlock := powInt.Cmp(job.BlockTarget) <= 0
	blockHashDisplay := ""

	if isBlock {
		blockHashDisplay = pow.DisplayHexFromInternal(powHash)
		var fullBlock bytes.Buffer
		fullBlock.Write(header[:])
		pow.WriteVarInt(&fullBlock, uint64(1+len(job.TemplateTxs)))
		if job.HasWitness {
			swCoinbase, err := pow.LegacyCoinbaseToSegwit(legacyCoinbase.Bytes())
			if err != nil {
				return false, []any{20, fmt.Sprintf("segwit coinbase error: %v", err), nil}
			}
			fullBlock.Write(swCoinbase)
		} else {
			fullBlock.Write(legacyCoinbase.Bytes())
		}
		for _, tx := range job.TemplateTxs {
			fullBlock.Write(tx)
		}

		if err := s.source.SubmitBlock(ctx, hex.EncodeToString(fullBlock.Bytes())); err != nil {
			log.Printf("[stratum] submitblock failed for %s: %v", blockHashDisplay, err)
			return false, []any{20, fmt.Sprintf("submitblock rejected: %v", err), nil}
		}
		s.blocksFound.Add(1)
		log.Printf("[stratum] BLOCK ACCEPTED height=%d hash=%s worker=%s", job.Height, blockHashDisplay, worker)
	}

	diffWeight := uint64(1)
	if s.cfg.ShareDiffNum >= s.cfg.ShareDiffDen && s.cfg.ShareDiffDen > 0 {
		diffWeight = s.cfg.ShareDiffNum / s.cfg.ShareDiffDen
	}
	_ = s.sink.RecordShare(ctx, ShareEvent{
		ShareID:    shareKey,
		Worker:     worker,
		JobID:      jobID,
		Height:     job.Height,
		Difficulty: diffWeight,
		IsBlock:    isBlock,
		BlockHash:  blockHashDisplay,
		RewardSats: job.CoinbaseValue,
	})

	if isBlock {
		go func() {
			_ = s.RefreshTemplate(context.Background())
		}()
	}

	return true, nil
}

func (s *Server) sendDifficulty(cc *clientConn) {
	diff := float64(s.cfg.ShareDiffNum) / float64(s.cfg.ShareDiffDen)
	s.sendJSON(cc, stratumNotify{
		ID:     nil,
		Method: "mining.set_difficulty",
		Params: []any{diff},
	})
}

func (s *Server) sendNotify(cc *clientConn, job *Job, cleanJobs bool) {
	s.sendJSON(cc, stratumNotify{
		ID:     nil,
		Method: "mining.notify",
		Params: []any{
			job.ID,
			job.StratumPrevHash,
			hex.EncodeToString(job.Coinb1),
			hex.EncodeToString(job.Coinb2),
			job.MerkleBranchesHex,
			fmt.Sprintf("%08x", job.Version),
			job.NBitsHex,
			job.NTimeHex,
			cleanJobs,
		},
	})
}

func (s *Server) broadcastJob(job *Job, cleanJobs bool) {
	s.mu.RLock()
	clients := make([]*clientConn, 0, len(s.clients))
	for cc := range s.clients {
		if cc.subscribed {
			clients = append(clients, cc)
		}
	}
	s.mu.RUnlock()

	for _, cc := range clients {
		s.sendNotify(cc, job, cleanJobs)
	}
}

func (s *Server) sendJSON(cc *clientConn, msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	b = append(b, '\n')
	cc.encMu.Lock()
	defer cc.encMu.Unlock()
	_, _ = cc.conn.Write(b)
}
