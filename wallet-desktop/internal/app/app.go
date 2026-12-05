package app

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
)

// Server provides a hardened local loopback-only desktop wallet HTTP API + embedded UI.
type Server struct {
	mux          *http.ServeMux
	sessionToken string
	indexHTML    string
}

// New creates a new wallet-desktop Server with embedded static assets,
// strict Host/Origin validation, CSP headers, and per-run random session token.
func New(webFS embed.FS) *Server {
	tokBytes := make([]byte, 32)
	_, _ = rand.Read(tokBytes)
	tok := hex.EncodeToString(tokBytes)

	rawHTML, _ := fs.ReadFile(webFS, "web/index.html")
	injected := strings.Replace(
		string(rawHTML),
		"<head>",
		"<head>\n  <meta name=\"oxc-session\" content=\""+tok+"\" />",
		1,
	)

	s := &Server{
		mux:          http.NewServeMux(),
		sessionToken: tok,
		indexHTML:    injected,
	}
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/v1/wallet/derive", s.requireSession(s.handleDerive))
	s.mux.HandleFunc("GET /", s.handleIndex)
	return s
}

// SessionToken returns the per-instance random session token (for tests).
func (s *Server) SessionToken() string {
	return s.sessionToken
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// DNS rebinding protection: strict Host allowlist
	if !isLoopbackHost(r.Host) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden host"})
		return
	}
	// CSRF protection: if Origin is present, it must be loopback
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !isLoopbackHost(u.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden origin"})
			return
		}
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
	s.mux.ServeHTTP(w, r)
}

func isLoopbackHost(hostport string) bool {
	if hostport == "" {
		return false
	}
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "127.0.0.1" || host == "localhost" || host == "::1" || host == "[::1]"
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		provided := strings.TrimSpace(r.Header.Get("X-OXC-Session"))
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(s.sessionToken)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or missing session token"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.indexHTML))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":     "oxcoin-wallet-desktop",
		"status":      "ok",
		"non_custody": true,
	})
}

func (s *Server) handleDerive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Network  string `json:"network"`
		Mnemonic string `json:"mnemonic"`
		Index    uint32 `json:"index"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.Network == "" {
		req.Network = "regtest"
	}
	netCfg, err := network.ByName(req.Network)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var mnemonic secrets.SecretString
	if req.Mnemonic == "" {
		mnemonic, err = hd.GenerateMnemonic(128)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	} else {
		mnemonic = secrets.NewSecretString(req.Mnemonic)
		if err := hd.ValidateMnemonic(mnemonic); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	seed, err := hd.MnemonicToSeed(mnemonic, secrets.NewSecretString(""))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer seed.Zero()

	master, err := hd.NewMasterKey(seed)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer master.Zero()

	k, err := hd.DeriveBIP84AddressKey(master, netCfg, 0, 0, req.Index)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer k.Zero()

	addr, err := k.P2WPKHAddress(netCfg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	desc, err := hd.WatchOnlyDescriptor(master, netCfg, 0)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"network":    netCfg.Name,
		"address":    addr,
		"descriptor": desc,
		"index":      req.Index,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
