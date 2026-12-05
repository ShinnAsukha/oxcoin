"""
OXCoin Windows Desktop Wallet (Feather-style Native GUI)
Non-custodial watch-only tracker & local BIP84 address/descriptor generator.
Communicates with local Public API (127.0.0.1:19410) and bin/oxc-wallet.exe.
Zero fake balances, zero cloud key custody.
"""

import argparse
import http.client
import json
import pathlib
import subprocess
import sys
import tkinter as tk
from tkinter import filedialog, messagebox, ttk
import urllib.parse

ROOT = pathlib.Path(__file__).resolve().parent.parent
WALLET_CLI = ROOT / "bin" / "oxc-wallet.exe"
DEFAULT_API = "http://127.0.0.1:19410"
DEFAULT_WATCH_ADDR = "roxc1qp2q4w7mwesae9rhpsqdnwu0rpcfpwvl6uwyhxv"

BG = "#0b0d12"
SURFACE = "#131722"
SURFACE_2 = "#1a1f2e"
BORDER = "#262d3d"
TEXT = "#f1f5f9"
MUTED = "#8b95a7"
ACCENT = "#f59e0b"
OK = "#22c55e"
ERR = "#ef4444"


def http_get_json(base_url: str, path: str) -> dict:
    u = urllib.parse.urlparse(base_url.rstrip("/"))
    host = u.hostname or "127.0.0.1"
    port = u.port or (443 if u.scheme == "https" else 80)
    conn = http.client.HTTPConnection(host, port, timeout=5)
    try:
        conn.request("GET", path)
        resp = conn.getresponse()
        raw = resp.read().decode("utf-8")
        data = json.loads(raw)
        if resp.status >= 400:
            raise RuntimeError(data.get("error", f"HTTP {resp.status}"))
        return data
    finally:
        conn.close()


def http_post_json(base_url: str, path: str, body: dict) -> dict:
    u = urllib.parse.urlparse(base_url.rstrip("/"))
    host = u.hostname or "127.0.0.1"
    port = u.port or (443 if u.scheme == "https" else 80)
    payload = json.dumps(body).encode("utf-8")
    conn = http.client.HTTPConnection(host, port, timeout=10)
    try:
        conn.request("POST", path, body=payload, headers={"Content-Type": "application/json"})
        resp = conn.getresponse()
        raw = resp.read().decode("utf-8")
        data = json.loads(raw)
        if resp.status >= 400:
            raise RuntimeError(data.get("error", f"HTTP {resp.status}"))
        return data
    finally:
        conn.close()


def derive_wallet_cli(network_name: str, index: int = 0) -> dict:
    if not WALLET_CLI.is_file():
        raise FileNotFoundError(f"Missing {WALLET_CLI}")
    out = subprocess.check_output(
        [str(WALLET_CLI), "derive", "-network", network_name, "-index", str(index)],
        text=True,
    )
    return json.loads(out)


class OXCoinWalletApp(tk.Tk):
    def __init__(self):
        super().__init__()
        self.title("OXCoin Wallet — Non-Custodial Desktop Client")
        self.geometry("940x620")
        self.configure(bg=BG)
        self.minsize(820, 540)

        self.api_url_var = tk.StringVar(value=DEFAULT_API)
        self.watch_addr_var = tk.StringVar(value=DEFAULT_WATCH_ADDR)
        self.balance_var = tk.StringVar(value="— OXC")
        self.status_var = tk.StringVar(value="Connecting...")
        self.net_var = tk.StringVar(value="NETWORK: —")

        self._configure_styles()
        self._build_ui()
        self.refresh_wallet()

    def _configure_styles(self):
        style = ttk.Style(self)
        style.theme_use("clam")
        style.configure("TNotebook", background=BG, borderwidth=0)
        style.configure("TNotebook.Tab", background=SURFACE, foreground=MUTED, padding=[14, 8], font=("Segoe UI", 10, "bold"))
        style.map("TNotebook.Tab", background=[("selected", SURFACE_2)], foreground=[("selected", ACCENT)])
        style.configure("Treeview", background=SURFACE, foreground=TEXT, fieldbackground=SURFACE, rowheight=26, borderwidth=0, font=("Consolas", 9))
        style.configure("Treeview.Heading", background=SURFACE_2, foreground=MUTED, font=("Segoe UI", 9, "bold"), relief="flat")

    def _build_ui(self):
        # Top Header
        top = tk.Frame(self, bg=SURFACE, height=58, highlightbackground=BORDER, highlightthickness=1)
        top.pack(fill="x")

        tk.Label(top, text="OXCoin", bg=SURFACE, fg=ACCENT, font=("Segoe UI", 14, "bold")).pack(side="left", padx=(16, 4), pady=12)
        tk.Label(top, text="Desktop Wallet", bg=SURFACE, fg=TEXT, font=("Segoe UI", 13)).pack(side="left", pady=12)

        tk.Label(top, textvariable=self.net_var, bg=SURFACE_2, fg=ACCENT, font=("Consolas", 9, "bold"), padx=10, pady=4).pack(side="right", padx=14)
        tk.Label(top, textvariable=self.balance_var, bg=SURFACE, fg=OK, font=("Consolas", 13, "bold")).pack(side="right", padx=12)

        # Tabs (Feather Wallet layout)
        nb = ttk.Notebook(self)
        nb.pack(fill="both", expand=True, padx=12, pady=(10, 6))

        self.tab_overview = tk.Frame(nb, bg=BG)
        self.tab_receive = tk.Frame(nb, bg=BG)
        self.tab_send = tk.Frame(nb, bg=BG)
        self.tab_backup = tk.Frame(nb, bg=BG)
        self.tab_network = tk.Frame(nb, bg=BG)

        nb.add(self.tab_overview, text="  Balance & UTXOs  ")
        nb.add(self.tab_receive, text="  Receive / Derive  ")
        nb.add(self.tab_send, text="  Send (Offline Sign)  ")
        nb.add(self.tab_backup, text="  Argon2id Backup  ")
        nb.add(self.tab_network, text="  Network & Info  ")

        self._build_overview_tab()
        self._build_receive_tab()
        self._build_send_tab()
        self._build_backup_tab()
        self._build_network_tab()

        # Bottom Status Bar
        bar = tk.Frame(self, bg=SURFACE, height=28, highlightbackground=BORDER, highlightthickness=1)
        bar.pack(fill="x", side="bottom")
        tk.Label(bar, textvariable=self.status_var, bg=SURFACE, fg=MUTED, font=("Consolas", 9)).pack(side="left", padx=12, pady=4)
        tk.Label(bar, text="Non-Custodial · Zero Cloud Key Storage", bg=SURFACE, fg=MUTED, font=("Segoe UI", 9)).pack(side="right", padx=12, pady=4)

    def _build_overview_tab(self):
        ctrl = tk.Frame(self.tab_overview, bg=SURFACE, padx=12, pady=12, highlightbackground=BORDER, highlightthickness=1)
        ctrl.pack(fill="x", pady=(8, 10))

        tk.Label(ctrl, text="Watch-Only Address:", bg=SURFACE, fg=MUTED, font=("Segoe UI", 9, "bold")).pack(side="left")
        entry = tk.Entry(ctrl, textvariable=self.watch_addr_var, bg=BG, fg=TEXT, insertbackground=TEXT, font=("Consolas", 10), relief="flat", width=56)
        entry.pack(side="left", padx=10, ipady=5, fill="x", expand=True)

        tk.Button(ctrl, text="Refresh Balance", command=self.refresh_wallet, bg=ACCENT, fg="#090a0d", font=("Segoe UI", 9, "bold"), relief="flat", padx=14, pady=5, cursor="hand2").pack(side="right")

        # UTXO Table
        cols = ("txid", "vout", "amount_oxc", "height", "coinbase")
        self.utxo_tree = ttk.Treeview(self.tab_overview, columns=cols, show="headings")
        for c, title, w in [
            ("txid", "Transaction ID (TxID)", 430),
            ("vout", "Vout", 60),
            ("amount_oxc", "Amount (OXC)", 140),
            ("height", "Block Height", 100),
            ("coinbase", "Coinbase", 90),
        ]:
            self.utxo_tree.heading(c, text=title)
            self.utxo_tree.column(c, width=w, anchor="w" if c == "txid" else "center")
        self.utxo_tree.pack(fill="both", expand=True)

    def _build_receive_tab(self):
        box = tk.Frame(self.tab_receive, bg=SURFACE, padx=16, pady=16, highlightbackground=BORDER, highlightthickness=1)
        box.pack(fill="both", expand=True, pady=8)

        row = tk.Frame(box, bg=SURFACE)
        row.pack(fill="x", pady=(0, 12))
        tk.Label(row, text="Network:", bg=SURFACE, fg=MUTED, font=("Segoe UI", 10)).pack(side="left")
        self.derive_net_var = tk.StringVar(value="regtest")
        ttk.Combobox(row, textvariable=self.derive_net_var, values=["regtest", "testnet", "mainnet"], state="readonly", width=12).pack(side="left", padx=8)
        tk.Button(row, text="Generate New BIP84 Address", command=self.on_derive, bg=ACCENT, fg="#090a0d", font=("Segoe UI", 9, "bold"), relief="flat", padx=12, pady=5, cursor="hand2").pack(side="left", padx=8)
        tk.Button(row, text="Use in Watch Tab", command=self.use_derived_addr, bg=SURFACE_2, fg=TEXT, font=("Segoe UI", 9), relief="flat", padx=10, pady=5, cursor="hand2").pack(side="left")

        self.derive_text = tk.Text(box, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", height=14, padx=12, pady=12)
        self.derive_text.pack(fill="both", expand=True)
        self.derive_text.insert("1.0", "Click 'Generate New BIP84 Address' to derive a local non-custodial oxc1/toxc1/roxc1 address via bin/oxc-wallet.exe.\nMnemonic is never written to disk or logs.")
        self.last_derived_addr = ""

    def _build_send_tab(self):
        box = tk.Frame(self.tab_send, bg=SURFACE, padx=18, pady=18, highlightbackground=BORDER, highlightthickness=1)
        box.pack(fill="both", expand=True, pady=8)
        tk.Label(box, text="Sign Locally & Broadcast via Public API", bg=SURFACE, fg=ACCENT, font=("Segoe UI", 11, "bold")).grid(row=0, column=0, columnspan=2, sticky="w", pady=(0, 10))

        self.send_net_var = tk.StringVar(value="regtest")
        self.send_to_var = tk.StringVar()
        self.send_amt_var = tk.StringVar(value="1.0")
        self.send_utxo_txid = tk.StringVar()
        self.send_utxo_vout = tk.StringVar(value="0")
        self.send_utxo_oxc = tk.StringVar(value="50.0")
        self.send_mnemonic_var = tk.StringVar()

        fields = [
            ("Network:", ttk.Combobox(box, textvariable=self.send_net_var, values=["regtest", "testnet", "mainnet"], state="readonly", width=15)),
            ("Recipient Address (oxc1/toxc1/roxc1):", tk.Entry(box, textvariable=self.send_to_var, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=54)),
            ("Amount (OXC):", tk.Entry(box, textvariable=self.send_amt_var, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=20)),
            ("Source UTXO TxID:", tk.Entry(box, textvariable=self.send_utxo_txid, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=54)),
            ("Source UTXO Vout / Amount OXC:", None),
            ("12-Word Mnemonic (RAM only):", tk.Entry(box, textvariable=self.send_mnemonic_var, show="*", bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=54)),
        ]
        for idx, (lbl, widget) in enumerate(fields, start=1):
            tk.Label(box, text=lbl, bg=SURFACE, fg=MUTED, font=("Segoe UI", 9)).grid(row=idx, column=0, sticky="w", pady=5, padx=(0, 10))
            if widget is not None:
                widget.grid(row=idx, column=1, sticky="w", pady=5, ipady=4)
            else:
                sub = tk.Frame(box, bg=SURFACE)
                sub.grid(row=idx, column=1, sticky="w", pady=5)
                tk.Entry(sub, textvariable=self.send_utxo_vout, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=8).pack(side="left", ipady=4)
                tk.Entry(sub, textvariable=self.send_utxo_oxc, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=16).pack(side="left", padx=8, ipady=4)

        tk.Button(box, text="Sign & Broadcast Transaction", command=self.on_send_tx, bg=ACCENT, fg="#090a0d", font=("Segoe UI", 9, "bold"), relief="flat", padx=14, pady=6, cursor="hand2").grid(row=7, column=1, sticky="w", pady=12)

    def _build_backup_tab(self):
        box = tk.Frame(self.tab_backup, bg=SURFACE, padx=18, pady=18, highlightbackground=BORDER, highlightthickness=1)
        box.pack(fill="both", expand=True, pady=8)
        tk.Label(box, text="Argon2id + AES-256-GCM Encrypted Wallet Backup", bg=SURFACE, fg=ACCENT, font=("Segoe UI", 11, "bold")).pack(anchor="w", pady=(0, 10))

        self.bkp_mnemonic_var = tk.StringVar()
        self.bkp_pass_var = tk.StringVar()

        f1 = tk.Frame(box, bg=SURFACE)
        f1.pack(fill="x", pady=4)
        tk.Label(f1, text="Mnemonic:", bg=SURFACE, fg=MUTED, width=14, anchor="w").pack(side="left")
        tk.Entry(f1, textvariable=self.bkp_mnemonic_var, show="*", bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat").pack(side="left", fill="x", expand=True, ipady=4)

        f2 = tk.Frame(box, bg=SURFACE)
        f2.pack(fill="x", pady=4)
        tk.Label(f2, text="Password:", bg=SURFACE, fg=MUTED, width=14, anchor="w").pack(side="left")
        tk.Entry(f2, textvariable=self.bkp_pass_var, show="*", bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat").pack(side="left", fill="x", expand=True, ipady=4)

        btns = tk.Frame(box, bg=SURFACE)
        btns.pack(fill="x", pady=12)
        tk.Button(btns, text="Save Encrypted Backup (.oxcwallet.json)", command=self.on_encrypt_backup, bg=ACCENT, fg="#090a0d", font=("Segoe UI", 9, "bold"), relief="flat", padx=12, pady=6, cursor="hand2").pack(side="left")
        tk.Button(btns, text="Decrypt & Restore Backup", command=self.on_decrypt_backup, bg=SURFACE_2, fg=TEXT, font=("Segoe UI", 9), relief="flat", padx=12, pady=6, cursor="hand2").pack(side="left", padx=10)

        self.bkp_out = tk.Text(box, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", height=8, padx=10, pady=10)
        self.bkp_out.pack(fill="both", expand=True)

    def _build_network_tab(self):
        box = tk.Frame(self.tab_network, bg=SURFACE, padx=16, pady=16, highlightbackground=BORDER, highlightthickness=1)
        box.pack(fill="both", expand=True, pady=8)

        row = tk.Frame(box, bg=SURFACE)
        row.pack(fill="x", pady=(0, 10))
        tk.Label(row, text="Public API Endpoint:", bg=SURFACE, fg=MUTED, font=("Segoe UI", 10)).pack(side="left")
        tk.Entry(row, textvariable=self.api_url_var, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", width=36).pack(side="left", padx=10, ipady=4)
        tk.Button(row, text="Check Node", command=self.refresh_wallet, bg=ACCENT, fg="#090a0d", font=("Segoe UI", 9, "bold"), relief="flat", padx=10, pady=4).pack(side="left")

        self.net_info_text = tk.Text(box, bg=BG, fg=TEXT, font=("Consolas", 10), relief="flat", height=14, padx=12, pady=12)
        self.net_info_text.pack(fill="both", expand=True)

    def refresh_wallet(self):
        base = self.api_url_var.get().strip()
        addr = self.watch_addr_var.get().strip()
        try:
            chain = http_get_json(base, "/api/v1/chain/info")
            net_name = str(chain.get("network", "unknown")).upper()
            tip_h = chain.get("tip_height", "—")
            self.net_var.set(f"{net_name} · #{tip_h}")
            self.status_var.set(f"Connected to {base} | Tip: #{tip_h} | Indexed Txs: {chain.get('tx_count', 0)}")

            self.net_info_text.delete("1.0", "end")
            self.net_info_text.insert("1.0", json.dumps(chain, indent=2))

            if addr:
                summary = http_get_json(base, f"/api/v1/address/{urllib.parse.quote(addr)}")
                bal_oxc = summary.get("balance_sat", 0) / 1e8
                self.balance_var.set(f"{bal_oxc:.8f} OXC")

                for item in self.utxo_tree.get_children():
                    self.utxo_tree.delete(item)
                for u in summary.get("utxos", []):
                    self.utxo_tree.insert("", "end", values=(
                        u["txid"],
                        u["vout"],
                        f"{u['amount_sat'] / 1e8:.8f}",
                        u["height"],
                        "Yes" if u.get("is_coinbase") else "No",
                    ))
        except Exception as exc:
            self.status_var.set(f"Offline / Error: {exc}")
            self.net_var.set("OFFLINE")

    def on_derive(self):
        try:
            res = derive_wallet_cli(self.derive_net_var.get(), 0)
            self.last_derived_addr = res["address"]
            self.derive_text.delete("1.0", "end")
            self.derive_text.insert(
                "1.0",
                f"Network:    {res['network']}\n"
                f"Address:    {res['address']}\n"
                f"Descriptor: {res['descriptor']}\n\n"
                f"Mnemonic (WRITE DOWN OFFLINE — NEVER SHARE):\n{res['mnemonic']}\n",
            )
        except Exception as exc:
            messagebox.showerror("Derive Error", str(exc))

    def use_derived_addr(self):
        if self.last_derived_addr:
            self.watch_addr_var.set(self.last_derived_addr)
            self.refresh_wallet()

    def on_encrypt_backup(self):
        m = self.bkp_mnemonic_var.get().strip()
        pw = self.bkp_pass_var.get()
        if not m or not pw:
            messagebox.showwarning("Missing Input", "Enter both mnemonic and password.")
            return
        path = filedialog.asksaveasfilename(defaultextension=".oxcwallet.json", filetypes=[("OXCoin Encrypted Wallet", "*.oxcwallet.json")])
        if not path:
            return
        try:
            out = subprocess.check_output([str(WALLET_CLI), "encrypt-backup", "-mnemonic", m, "-password", pw, "-out", path], text=True)
            self.bkp_out.delete("1.0", "end")
            self.bkp_out.insert("1.0", out)
        except Exception as exc:
            messagebox.showerror("Backup Error", str(exc))

    def on_decrypt_backup(self):
        pw = self.bkp_pass_var.get()
        if not pw:
            messagebox.showwarning("Missing Password", "Enter decryption password.")
            return
        path = filedialog.askopenfilename(filetypes=[("OXCoin Encrypted Wallet", "*.oxcwallet.json"), ("All Files", "*.*")])
        if not path:
            return
        try:
            out = json.loads(subprocess.check_output([str(WALLET_CLI), "decrypt-backup", "-in", path, "-password", pw], text=True))
            self.bkp_out.delete("1.0", "end")
            self.bkp_out.insert("1.0", "Decrypted successfully (kept in RAM only).\nAddress derived from index 0: ...")
            self.send_mnemonic_var.set(out["mnemonic"])
        except Exception as exc:
            messagebox.showerror("Decrypt Error", str(exc))

    def on_send_tx(self):
        net = self.send_net_var.get()
        to_addr = self.send_to_var.get().strip()
        txid = self.send_utxo_txid.get().strip()
        vout = self.send_utxo_vout.get().strip()
        m = self.send_mnemonic_var.get().strip()
        if not all([to_addr, txid, m]):
            messagebox.showwarning("Missing Fields", "Recipient, UTXO TxID, and Mnemonic are required.")
            return
        try:
            utxo_sat = int(round(float(self.send_utxo_oxc.get()) * 1e8))
            amt_sat = int(round(float(self.send_amt_var.get()) * 1e8))
            change_addr = self.watch_addr_var.get().strip() or to_addr
            signed = json.loads(subprocess.check_output([
                str(WALLET_CLI), "sign",
                "-network", net, "-mnemonic", m, "-index", "0",
                "-txid", txid, "-vout", vout, "-utxo-sat", str(utxo_sat),
                "-to", to_addr, "-amount-sat", str(amt_sat), "-change", change_addr, "-fee-rate", "2",
            ], text=True))
            ok = messagebox.askyesno(
                "Confirm Transaction Broadcast",
                f"Network: {net}\nTo: {to_addr}\nAmount: {amt_sat / 1e8:.8f} OXC\nFee: {signed['fee_sat']} sat\nTxID: {signed['txid']}\n\nBroadcast now?",
            )
            if not ok:
                return
            res = http_post_json(self.api_url_var.get().strip(), "/api/v1/tx/broadcast", {"raw_hex": signed["raw_hex"]})
            messagebox.showinfo("Broadcast Accepted", f"TxID: {res['txid']}")
            self.refresh_wallet()
        except Exception as exc:
            messagebox.showerror("Transaction Error", str(exc))


def run_selftest():
    derived = derive_wallet_cli("regtest", 0)
    assert derived["address"].startswith("roxc1q"), derived
    info = http_get_json(DEFAULT_API, "/api/v1/chain/info")
    summary = http_get_json(DEFAULT_API, f"/api/v1/address/{DEFAULT_WATCH_ADDR}")
    print(json.dumps({
        "selftest": "PASS",
        "derived_sample": derived["address"],
        "api_network": info.get("network"),
        "tip_height": info.get("tip_height"),
        "watch_balance_oxc": summary.get("balance_sat", 0) / 1e8,
    }, indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--selftest", action="store_true", help="Verify wallet CLI and API connectivity without opening GUI")
    args = parser.parse_args()
    if args.selftest:
        run_selftest()
        sys.exit(0)
    app = OXCoinWalletApp()
    app.mainloop()

