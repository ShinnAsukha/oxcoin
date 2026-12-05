/**
 * Zero-dependency ESM JavaScript/TypeScript SDK for OXCoin Public API v1.
 */
export class OXCoinClient {
  constructor(baseUrl = "http://127.0.0.1:19410") {
    this.baseUrl = baseUrl.replace(/\/+$/, "");
  }

  async _request(path, options = {}) {
    const res = await fetch(`${this.baseUrl}${path}`, options);
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  health() { return this._request("/api/v1/health"); }
  chainInfo() { return this._request("/api/v1/chain/info"); }
  recentBlocks(limit = 20) { return this._request(`/api/v1/blocks?limit=${limit}`); }
  block(id) { return this._request(`/api/v1/blocks/${encodeURIComponent(id)}`); }
  mempool() { return this._request("/api/v1/mempool"); }
  tx(txid) { return this._request(`/api/v1/tx/${encodeURIComponent(txid)}`); }
  address(addr) { return this._request(`/api/v1/address/${encodeURIComponent(addr)}`); }
  broadcastTx(rawHex) {
    return this._request("/api/v1/tx/broadcast", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ raw_hex: rawHex }),
    });
  }
}

