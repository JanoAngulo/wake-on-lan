package main

import (
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxBodyBytes = 4096

func nowMs() int64 { return time.Now().UnixMilli() }

// --- SignedExchange (SignedExchange.kt) ---

type SignedExchange struct {
	keyFn    func() []byte
	verifier *RequestVerifier
	clock    func() int64
}

// NewSignedExchange wraps a verifier. One verifier is shared process-wide
// (spec decision: nonce memory survives listener rebuilds; strictly stronger
// than the Kotlin tray agent's per-generation reset, wire-safe because the
// phone uses fresh nonces).
func NewSignedExchange(keyFn func() []byte, clock func() int64) *SignedExchange {
	if clock == nil {
		clock = nowMs
	}
	return &SignedExchange{keyFn: keyFn, clock: clock, verifier: NewRequestVerifier(keyFn, clock)}
}

func NewSignedExchangeWithVerifier(v *RequestVerifier, keyFn func() []byte, clock func() int64) *SignedExchange {
	if clock == nil {
		clock = nowMs
	}
	return &SignedExchange{keyFn: keyFn, clock: clock, verifier: v}
}

// Verify runs the header check then the verifier. On failure it writes the
// 401 ErrorBody and returns false.
func (e *SignedExchange) Verify(w http.ResponseWriter, r *http.Request, path string, body []byte) bool {
	tsStr := r.Header.Get(HeaderTimestamp)
	nonce := r.Header.Get(HeaderNonce)
	sig := r.Header.Get(HeaderSignature)
	key := e.keyFn()
	if tsStr == "" || nonce == "" || sig == "" {
		if key == nil {
			writeError(w, e.clock(), http.StatusUnauthorized, "not_paired", nil)
		} else {
			writeError(w, e.clock(), http.StatusUnauthorized, "bad_signature", nil)
		}
		return false
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		if key == nil {
			writeError(w, e.clock(), http.StatusUnauthorized, "not_paired", nil)
		} else {
			writeError(w, e.clock(), http.StatusUnauthorized, "bad_signature", nil)
		}
		return false
	}
	result := e.verifier.Verify(r.Method, path, body, SignedHeaders{TimestampMs: ts, Nonce: nonce, Signature: sig})
	switch result {
	case VerifyOK:
		return true
	case VerifyStale:
		proof := StaleProof(key, nonce, e.clock())
		writeError(w, e.clock(), http.StatusUnauthorized, "stale", &proof)
		return false
	default:
		writeError(w, e.clock(), http.StatusUnauthorized, string(result), nil)
		return false
	}
}

func writeError(w http.ResponseWriter, now int64, status int, code string, proof *string) {
	writeJSON(w, status, ErrorBody{Error: code, ServerTimeMs: now, Proof: proof})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// readCapped reads at most maxBodyBytes+1 bytes; over the cap reports false
// (caller replies 413) and refuses to read further.
func readCapped(r *http.Request) ([]byte, bool) {
	if r.ContentLength > maxBodyBytes {
		// Refuse without reading the body (mirrors the Content-Length fast path).
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, false
	}
	if len(body) > maxBodyBytes {
		return nil, false
	}
	if body == nil {
		body = []byte{}
	}
	return body, true
}

// --- AgentServer (47613) ---

type AgentServer struct {
	info      func() HostInfo
	scheduler *CommandScheduler
	store     *SecretStore
	pairing   *PairingMode
	clock     func() int64
	onPaired  func()
	exchange  *SignedExchange
	unlock    *PipeUnlockRelay
	onTheme   func(id string)

	mu      sync.Mutex
	session *pairSession
}

type pairSession struct {
	code        string
	phonePub    string
	privKey     []byte
	transcript  []byte
	agentPubB64 string
}

func NewAgentServer(info func() HostInfo, scheduler *CommandScheduler, store *SecretStore,
	pairing *PairingMode, clock func() int64, onPaired func(), exchange *SignedExchange, unlock *PipeUnlockRelay) *AgentServer {
	if clock == nil {
		clock = nowMs
	}
	return &AgentServer{info: info, scheduler: scheduler, store: store, pairing: pairing,
		clock: clock, onPaired: onPaired, exchange: exchange, unlock: unlock}
}

func (s *AgentServer) Handler() http.Handler {
	return http.HandlerFunc(s.route)
}

func (s *AgentServer) route(w http.ResponseWriter, r *http.Request) {
	body, ok := readCapped(r)
	if !ok {
		writeError(w, s.clock(), http.StatusRequestEntityTooLarge, "too_large", nil)
		return
	}
	path := r.URL.EscapedPath()
	method := strings.ToUpper(r.Method)

	switch {
	case method == "GET" && path == PathStatus:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		h := s.info()
		writeJSON(w, http.StatusOK, StatusResponse{
			Hostname: h.Hostname, IP: h.IP, MAC: h.MAC,
			UptimeSeconds: UptimeSeconds(), AgentVersion: AgentVersion,
			ServerTimeMs: s.clock(), Pending: s.scheduler.Pending(),
			Link: strPtr(h.Link), LockScreen: s.unlock.LockScreen(),
		})
	case method == "POST" && path == PathCommand:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		var req CommandRequest
		if err := json.Unmarshal(body, &req); err != nil || !req.Action.Valid() {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		writeJSON(w, http.StatusOK, s.scheduler.Submit(req.Action))
	case method == "POST" && path == PathCommandCancel:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		var req CancelRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		writeJSON(w, http.StatusOK, CancelResponse{Cancelled: s.scheduler.Cancel(req.ID)})
	case method == "POST" && path == PathUnlock:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		var req UnlockRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		secret := s.store.Load()
		if secret == nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		pw := OpenPassword(secret, r.Header.Get(HeaderNonce), req)
		if pw == nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		writeJSON(w, http.StatusOK, s.unlock.Relay(pw))
	case method == "POST" && path == PathPairStart:
		s.pairStart(w, body)
	case method == "POST" && path == PathPairFinish:
		s.pairFinish(w, body)
	default:
		writeError(w, s.clock(), http.StatusNotFound, "not_found", nil)
	}
}

func (s *AgentServer) pairStart(w http.ResponseWriter, body []byte) {
	codePtr := s.pairing.ActiveCode()
	if codePtr == nil {
		writeError(w, s.clock(), http.StatusConflict, "not_pairing", nil)
		return
	}
	var req PairStart
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
		return
	}
	if req.ThemeID != "" && s.onTheme != nil {
		s.onTheme(req.ThemeID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil && s.session.code == *codePtr {
		writeError(w, s.clock(), http.StatusConflict, "busy", nil)
		return
	}
	priv, err := GenerateX25519()
	if err != nil {
		writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
		return
	}
	agentPubB64 := EncodePublic(priv.PublicKey())
	transcript := Transcript(req.PhonePublicKey, agentPubB64)
	s.session = &pairSession{
		code: *codePtr, phonePub: req.PhonePublicKey,
		privKey:    priv.Bytes(),
		transcript: transcript, agentPubB64: agentPubB64,
	}
	writeJSON(w, http.StatusOK, PairOffer{AgentPublicKey: agentPubB64})
}

func (s *AgentServer) pairFinish(w http.ResponseWriter, body []byte) {
	s.mu.Lock()
	sess := s.session
	active := s.pairing.ActiveCode()
	if sess == nil || active == nil || *active != sess.code {
		s.mu.Unlock()
		writeError(w, s.clock(), http.StatusConflict, "not_pairing", nil)
		return
	}
	var req PairFinish
	if err := json.Unmarshal(body, &req); err != nil {
		// Session and code survive an unparseable finish.
		s.mu.Unlock()
		writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
		return
	}
	code := sess.code
	transcript := sess.transcript
	phonePub := sess.phonePub
	privBytes := sess.privKey
	// Exactly one parsed finish attempt: clear session + end pairing now.
	s.session = nil
	s.pairing.End()
	s.mu.Unlock()

	expected := ConfirmTag(code, "phone", transcript)
	tagOK := hmac.Equal([]byte(expected), []byte(req.PhoneConfirm))
	if req.PhonePublicKey != phonePub || !tagOK {
		writeError(w, s.clock(), http.StatusForbidden, "bad_code", nil)
		return
	}
	peerPub, err := DecodePublic(phonePub)
	if err != nil {
		writeError(w, s.clock(), http.StatusForbidden, "bad_code", nil)
		return
	}
	ownPriv, err := privFromBytes(privBytes)
	if err != nil {
		writeError(w, s.clock(), http.StatusForbidden, "bad_code", nil)
		return
	}
	secret, err := DeriveSecret(ownPriv, peerPub, transcript)
	if err != nil {
		writeError(w, s.clock(), http.StatusForbidden, "bad_code", nil)
		return
	}
	if err := s.store.Save(secret); err != nil {
		writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
		return
	}
	if req.ThemeID != "" && s.onTheme != nil {
		s.onTheme(req.ThemeID)
	}
	if s.onPaired != nil {
		s.onPaired()
	}
	writeJSON(w, http.StatusOK, PairConfirmed{AgentConfirm: ConfirmTag(code, "agent", transcript)})
}

// --- DiscoveryResponder (UDP 47614) ---

type DiscoveryResponder struct {
	info     func() HostInfo
	nic      NicInfo
	httpPort int

	mu   sync.Mutex
	conn *net.UDPConn
}

func NewDiscoveryResponder(info func() HostInfo, nic NicInfo, httpPort int) *DiscoveryResponder {
	return &DiscoveryResponder{info: info, nic: nic, httpPort: httpPort}
}

// Handle returns reply bytes or nil (drop silently).
func (d *DiscoveryResponder) Handle(payload []byte, fromIP string) []byte {
	if strings.TrimSpace(string(payload)) != DiscoveryProbe {
		return nil
	}
	if net.ParseIP(fromIP) == nil || net.ParseIP(fromIP).To4() == nil {
		return nil
	}
	if !SameSubnet(fromIP, d.nic.IPv4, d.nic.PrefixLen) {
		return nil
	}
	h := d.info()
	data, _ := json.Marshal(DiscoveryReply{
		Hostname: h.Hostname, IP: h.IP, MAC: h.MAC,
		HTTPPort: d.httpPort, AgentVersion: AgentVersion,
	})
	return data
}

func (d *DiscoveryResponder) Start(port int) error {
	addr := &net.UDPAddr{Port: port}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.conn = conn
	d.mu.Unlock()
	go func() {
		buf := make([]byte, 256)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			payload := append([]byte(nil), buf[:n]...)
			reply := d.Handle(payload, from.IP.String())
			if reply != nil {
				_, _ = conn.WriteToUDP(reply, from)
			}
		}
	}()
	return nil
}

func (d *DiscoveryResponder) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		_ = d.conn.Close()
		d.conn = nil
	}
}

// --- SignInServer (47615) ---

type SignInServer struct {
	mac      func() string
	keys     func() []byte
	clock    func() int64
	unlock   *PipeUnlockRelay
	exchange *SignedExchange

	active atomic.Int64
	server *http.Server
}

func NewSignInServer(mac func() string, keys func() []byte, clock func() int64,
	unlock *PipeUnlockRelay, exchange *SignedExchange) *SignInServer {
	if clock == nil {
		clock = nowMs
	}
	return &SignInServer{mac: mac, keys: keys, clock: clock, unlock: unlock, exchange: exchange}
}

func (s *SignInServer) Busy() bool { return s.active.Load() > 0 }

func (s *SignInServer) ListenAndServe(addr string) error {
	s.server = &http.Server{
		Addr:              addr,
		Handler:           http.HandlerFunc(s.route),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	return s.server.ListenAndServe()
}

func (s *SignInServer) Shutdown() {
	if s.server != nil {
		_ = s.server.Close()
	}
}

func (s *SignInServer) route(w http.ResponseWriter, r *http.Request) {
	s.active.Add(1)
	defer s.active.Add(-1)
	body, ok := readCapped(r)
	if !ok {
		writeError(w, s.clock(), http.StatusRequestEntityTooLarge, "too_large", nil)
		return
	}
	path := r.URL.EscapedPath()
	method := strings.ToUpper(r.Method)
	switch {
	case method == "GET" && path == PathSignInStatus:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		ls := s.unlock.LockScreen()
		writeJSON(w, http.StatusOK, SignInStatus{
			MAC: s.mac(), ServerTimeMs: s.clock(), SignInScreen: ls != nil && *ls,
		})
	case method == "POST" && path == PathSignInUnlock:
		if !s.exchange.Verify(w, r, path, body) {
			return
		}
		var req UnlockRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		key := s.keys()
		if key == nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		pw := OpenPassword(key, r.Header.Get(HeaderNonce), req)
		if pw == nil {
			writeError(w, s.clock(), http.StatusBadRequest, "bad_request", nil)
			return
		}
		writeJSON(w, http.StatusOK, s.unlock.Relay(pw))
	default:
		writeError(w, s.clock(), http.StatusNotFound, "not_found", nil)
	}
}

// --- SignInGate (SignInGate.kt) ---

// SignInGate keeps the 47615 port open only while the credential-provider
// pipe exists: 5s grace after the pipe vanishes, in-flight drain, 25s hard cap.
type SignInGate struct {
	pipeExists func() bool
	inFlight   func() bool
	clock      func() int64 // epoch ms
	open       func() error
	closeFn    func()
	graceMs    int64
	maxBusyMs  int64
	log        func(string)

	mu          sync.Mutex
	isOpen      bool
	absentSince *int64
	lastOpenErr string
}

func NewSignInGate(pipeExists, inFlight func() bool, clock func() int64,
	open func() error, closeFn func(), log func(string)) *SignInGate {
	if clock == nil {
		clock = nowMs
	}
	return &SignInGate{pipeExists: pipeExists, inFlight: inFlight, clock: clock,
		open: open, closeFn: closeFn, graceMs: 5000, maxBusyMs: 20000, log: log}
}

func (g *SignInGate) IsOpen() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.isOpen
}

func (g *SignInGate) Tick() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pipeExists() {
		g.absentSince = nil
		if !g.isOpen {
			if err := g.open(); err != nil {
				msg := err.Error()
				if msg != g.lastOpenErr {
					g.lastOpenErr = msg
					if g.log != nil {
						g.log(fmt.Sprintf("sign-in port didn't open: %s", msg))
					}
				}
				return
			}
			g.isOpen = true
			g.lastOpenErr = ""
		}
		return
	}
	if !g.isOpen {
		return
	}
	now := g.clock()
	if g.absentSince == nil {
		t := now
		g.absentSince = &t
		return
	}
	gone := now - *g.absentSince
	if gone >= g.graceMs && (!g.inFlight() || gone >= g.graceMs+g.maxBusyMs) {
		g.closeFn()
		g.isOpen = false
		g.absentSince = nil
	}
}

// Reset closes immediately (next tick reopens if the pipe is still present).
func (g *SignInGate) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.isOpen {
		g.closeFn()
		g.isOpen = false
	}
	g.absentSince = nil
}

func strPtr(s string) *string { return &s }
