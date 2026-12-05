package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

// Client is a minimal JSON-RPC 2.0 client for oxcoind.
type Client struct {
	URL        string
	User       string
	Password   string
	HTTPClient *http.Client
}

// NewClient creates a new oxcoind RPC client.
func NewClient(url, user, password string) *Client {
	return &Client{
		URL:      url,
		User:     user,
		Password: password,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// BlockVerbose represents oxcoind getblock verbosity=2 output.
type BlockVerbose struct {
	Hash              string      `json:"hash"`
	Confirmations     int64       `json:"confirmations"`
	Height            int64       `json:"height"`
	Time              int64       `json:"time"`
	PreviousBlockHash string      `json:"previousblockhash"`
	NextBlockHash     string      `json:"nextblockhash,omitempty"`
	Tx                []TxVerbose `json:"tx"`
}

// TxVerbose represents a transaction inside getblock verbosity=2.
type TxVerbose struct {
	TxID string `json:"txid"`
	Vin  []struct {
		TxID     string `json:"txid"`
		Vout     uint32 `json:"vout"`
		Coinbase string `json:"coinbase,omitempty"`
	} `json:"vin"`
	Vout []struct {
		Value        float64 `json:"value"`
		N            uint32  `json:"n"`
		ScriptPubKey struct {
			Address string `json:"address"`
			Type    string `json:"type"`
		} `json:"scriptPubKey"`
	} `json:"vout"`
}

// CoinToSatoshis converts a JSON float64 OXC value from oxcoind RPC into exact int64 satoshis.
func CoinToSatoshis(v float64) int64 {
	return int64(math.Round(v * 100_000_000))
}

func (c *Client) Call(ctx context.Context, method string, params ...any) (json.RawMessage, error) {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      "oxc-indexer",
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.User != "" || c.Password != "" {
		req.SetBasicAuth(c.User, c.Password)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var out rpcResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("rpc decode (%d): %w", resp.StatusCode, err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("rpc %s error %d: %s", method, out.Error.Code, out.Error.Message)
	}
	return out.Result, nil
}

func (c *Client) GetBlockCount(ctx context.Context) (int64, error) {
	raw, err := c.Call(ctx, "getblockcount")
	if err != nil {
		return 0, err
	}
	var h int64
	return h, json.Unmarshal(raw, &h)
}

func (c *Client) GetBlockHash(ctx context.Context, height int64) (string, error) {
	raw, err := c.Call(ctx, "getblockhash", height)
	if err != nil {
		return "", err
	}
	var hash string
	return hash, json.Unmarshal(raw, &hash)
}

func (c *Client) GetBlockVerbose(ctx context.Context, hash string) (*BlockVerbose, error) {
	raw, err := c.Call(ctx, "getblock", hash, 2)
	if err != nil {
		return nil, err
	}
	var blk BlockVerbose
	if err := json.Unmarshal(raw, &blk); err != nil {
		return nil, err
	}
	return &blk, nil
}

func (c *Client) SendRawTransaction(ctx context.Context, hexTx string) (string, error) {
	raw, err := c.Call(ctx, "sendrawtransaction", hexTx)
	if err != nil {
		return "", err
	}
	var txid string
	return txid, json.Unmarshal(raw, &txid)
}

func (c *Client) GetRawMempool(ctx context.Context) ([]string, error) {
	raw, err := c.Call(ctx, "getrawmempool", false)
	if err != nil {
		return nil, err
	}
	var txids []string
	return txids, json.Unmarshal(raw, &txids)
}
