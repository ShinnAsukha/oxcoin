package store

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/oxcoin/indexer/pkg/rpc"
)

type walEntry struct {
	Type   string            `json:"type"` // "block" or "rollback"
	Block  *rpc.BlockVerbose `json:"block,omitempty"`
	Target int64             `json:"target,omitempty"`
}

// AppendBlockWAL appends a single block record to an append-only NDJSON write-ahead log (O(1) write).
func AppendBlockWAL(path string, blk *rpc.BlockVerbose) error {
	if path == "" || blk == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(walEntry{Type: "block", Block: blk})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// AppendRollbackWAL appends a reorg rollback marker to the WAL.
func AppendRollbackWAL(path string) error {
	if path == "" {
		return nil
	}
	line, err := json.Marshal(walEntry{Type: "rollback"})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReplayWAL reconstructs a Store by replaying an append-only WAL file from disk.
func ReplayWAL(path string) (*Store, error) {
	s := NewStore()
	if path == "" {
		return s, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 32*1024*1024)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var ev walEntry
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return nil, err
		}
		switch ev.Type {
		case "block":
			if err := s.ApplyBlock(ev.Block); err != nil {
				return nil, err
			}
		case "rollback":
			if err := s.RollbackTip(); err != nil {
				return nil, err
			}
		}
	}
	return s, sc.Err()
}

