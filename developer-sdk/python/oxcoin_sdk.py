"""Minimal zero-dependency Python SDK for OXCoin Public API v1."""

import json
import urllib.request


class OXCoinClient:
    def __init__(self, base_url: str = "http://127.0.0.1:19410", timeout: float = 10.0):
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout

    def _request(self, path: str, method: str = "GET", body: dict | None = None) -> dict:
        data = json.dumps(body).encode("utf-8") if body is not None else None
        headers = {"Content-Type": "application/json"} if data is not None else {}
        req = urllib.request.Request(f"{self.base_url}{path}", data=data, headers=headers, method=method)
        with urllib.request.urlopen(req, timeout=self.timeout) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def health(self) -> dict:
        return self._request("/api/v1/health")

    def chain_info(self) -> dict:
        return self._request("/api/v1/chain/info")

    def block(self, hash_or_height: str | int) -> dict:
        return self._request(f"/api/v1/blocks/{hash_or_height}")

    def tx(self, txid: str) -> dict:
        return self._request(f"/api/v1/tx/{txid}")

    def address(self, addr: str) -> dict:
        return self._request(f"/api/v1/address/{addr}")

    def broadcast_tx(self, raw_hex: str) -> dict:
        return self._request("/api/v1/tx/broadcast", method="POST", body={"raw_hex": raw_hex})

