package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is a minimal JSON-RPC 2.0 client for oxcoind.
type Client struct {
	endpoint   string
	user       string
	pass       string
	httpClient *http.Client
}

// NewClient creates a new oxcoind JSON-RPC client.
func NewClient(endpoint, user, pass string) *Client {
	return &Client{
		endpoint: endpoint,
		user:     user,
		pass:     pass,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
	ID     string          `json:"id"`
}

// TemplateTx represents a transaction entry returned by getblocktemplate.
type TemplateTx struct {
	Data   string `json:"data"`
	TxID   string `json:"txid"`
	Hash   string `json:"hash"`
	Fee    int64  `json:"fee"`
	SigOps int64  `json:"sigops"`
	Weight int64  `json:"weight"`
}

// BlockTemplate represents the relevant fields of oxcoind's getblocktemplate response.
type BlockTemplate struct {
	Version                  uint32       `json:"version"`
	PreviousBlockHash        string       `json:"previousblockhash"`
	Transactions             []TemplateTx `json:"transactions"`
	CoinbaseValue            int64        `json:"coinbasevalue"`
	LongpollID               string       `json:"longpollid"`
	Target                   string       `json:"target"`
	MinTime                  int64        `json:"mintime"`
	CurTime                  uint32       `json:"curtime"`
	Bits                     string       `json:"bits"`
	Height                   int64        `json:"height"`
	DefaultWitnessCommitment string       `json:"default_witness_commitment"`
}

// BlockchainInfo represents a subset of getblockchaininfo.
type BlockchainInfo struct {
	Chain         string `json:"chain"`
	Blocks        int64  `json:"blocks"`
	BestBlockHash string `json:"bestblockhash"`
}

// Call executes a raw JSON-RPC method against oxcoind.
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      "oxc-gateway",
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return fmt.Errorf("marshal rpc request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create rpc request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.user, c.pass)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("rpc call %s: %w", method, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read rpc response %s: %w", method, err)
	}
	if resp.StatusCode >= 400 && len(raw) == 0 {
		return fmt.Errorf("rpc %s HTTP %d", method, resp.StatusCode)
	}

	var decoded rpcResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return fmt.Errorf("unmarshal rpc response %s: %w (raw=%s)", method, err, string(raw))
	}
	if decoded.Error != nil {
		return fmt.Errorf("rpc %s error %d: %s", method, decoded.Error.Code, decoded.Error.Message)
	}
	if out != nil && len(decoded.Result) > 0 && string(decoded.Result) != "null" {
		if err := json.Unmarshal(decoded.Result, out); err != nil {
			return fmt.Errorf("unmarshal rpc result %s: %w", method, err)
		}
	}
	return nil
}

// GetBlockTemplate calls getblocktemplate with rules: ["segwit"].
func (c *Client) GetBlockTemplate(ctx context.Context) (*BlockTemplate, error) {
	var tmpl BlockTemplate
	params := []any{map[string]any{"rules": []string{"segwit"}}}
	if err := c.Call(ctx, "getblocktemplate", params, &tmpl); err != nil {
		return nil, err
	}
	return &tmpl, nil
}

// SubmitBlock submits a hex-encoded full block to oxcoind.
// Returns nil if accepted (submitblock returns null on success, or an error string if rejected).
func (c *Client) SubmitBlock(ctx context.Context, blockHex string) error {
	var rejection *string
	if err := c.Call(ctx, "submitblock", []any{blockHex}, &rejection); err != nil {
		return err
	}
	if rejection != nil && *rejection != "" {
		return fmt.Errorf("submitblock rejected: %s", *rejection)
	}
	return nil
}

// GetBlockchainInfo returns basic chain state from oxcoind.
func (c *Client) GetBlockchainInfo(ctx context.Context) (*BlockchainInfo, error) {
	var info BlockchainInfo
	if err := c.Call(ctx, "getblockchaininfo", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

