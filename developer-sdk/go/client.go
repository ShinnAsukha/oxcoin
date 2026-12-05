package oxcoinsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client is a lightweight Go client for OXCoin Public API v1.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient creates a new OXCoin Public API client.
func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) getJSON(ctx context.Context, path string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http %d: %v", resp.StatusCode, out["error"])
	}
	return out, nil
}

func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	return c.getJSON(ctx, "/api/v1/health")
}

func (c *Client) ChainInfo(ctx context.Context) (map[string]any, error) {
	return c.getJSON(ctx, "/api/v1/chain/info")
}

func (c *Client) RecentBlocks(ctx context.Context, limit int) (map[string]any, error) {
	return c.getJSON(ctx, fmt.Sprintf("/api/v1/blocks?limit=%d", limit))
}

func (c *Client) Mempool(ctx context.Context) (map[string]any, error) {
	return c.getJSON(ctx, "/api/v1/mempool")
}

func (c *Client) Address(ctx context.Context, addr string) (map[string]any, error) {
	return c.getJSON(ctx, "/api/v1/address/"+addr)
}

func (c *Client) BroadcastTx(ctx context.Context, rawHex string) (map[string]any, error) {
	body, _ := json.Marshal(map[string]string{"raw_hex": rawHex})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/tx/broadcast", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http %d: %v", resp.StatusCode, out["error"])
	}
	return out, nil
}

