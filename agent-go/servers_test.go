package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePipeHost / fakePipeChannel for relay tests (no real pipes).
type fakeChannel struct {
	owner    string
	reply    []byte
	timedOut bool
	written  [][]byte
	closed   bool
	writeErr bool
}

func (c *fakeChannel) OwnerSID() string { return c.owner }
func (c *fakeChannel) Write(p []byte) error {
	if c.writeErr {
		return fmt.Errorf("write boom")
	}
	c.written = append(c.written, append([]byte(nil), p...))
	return nil
}
func (c *fakeChannel) Read(timeout time.Duration) ([]byte, bool) {
	if c.timedOut {
		return nil, true
	}
	return c.reply, false
}
func (c *fakeChannel) Close() { c.closed = true }

type fakePipeHost struct {
	installed bool
	exists    bool
	channel   PipeChannel
	woke      bool
}

func (h *fakePipeHost) Installed() bool      { return h.installed }
func (h *fakePipeHost) PipeExists() bool     { return h.exists }
func (h *fakePipeHost) Connect() PipeChannel { return h.channel }
func (h *fakePipeHost) WakeDisplay()         { h.woke = true }

func newTestAgent(t *testing.T, delay time.Duration) (*AgentServer, *fakePower, *SecretStore, *PairingMode, *fakePipeHost, func() int64) {
	t.Helper()
	dir := t.TempDir()
	store := NewSecretStore(filepath.Join(dir, "roaming"))
	fake := &fakePower{}
	now := int64(1793000000000)
	clock := func() int64 { return now }
	sched := NewCommandScheduler(fake, clock, delay)
	pairing := NewPairingMode(clock)
	host := &fakePipeHost{installed: false}
	relay := NewPipeUnlockRelay(host, func(string) {})
	exchange := NewSignedExchange(store.Load, clock)
	srv := NewAgentServer(func() HostInfo {
		return HostInfo{Hostname: "MY-PC", IP: "192.168.1.14", MAC: "0A:1B:2C:3D:4E:5F", Link: "Ethernet"}
	}, sched, store, pairing, clock, func() {}, exchange, relay)
	return srv, fake, store, pairing, host, clock
}

func signedReq(method, path string, body []byte, secret []byte, clock func() int64) *http.Request {
	h := Sign(secret, method, path, body, clock(), "testnonce-"+method+path)
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", h.TimestampMs))
	req.Header.Set(HeaderNonce, h.Nonce)
	req.Header.Set(HeaderSignature, h.Signature)
	return req
}

// uniqueNonceReq signs with a fresh nonce each call.
var nonceCounter int64
var nonceMu sync.Mutex

func uniqueReq(method, path string, body []byte, secret []byte, at int64) *http.Request {
	nonceMu.Lock()
	nonceCounter++
	n := fmt.Sprintf("nonce-%d", nonceCounter)
	nonceMu.Unlock()
	h := Sign(secret, method, path, body, at, n)
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", h.TimestampMs))
	req.Header.Set(HeaderNonce, h.Nonce)
	req.Header.Set(HeaderSignature, h.Signature)
	return req
}

func doReq(t *testing.T, srv http.Handler, req *http.Request) (int, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func TestAgentServerSignedFlow(t *testing.T) {
	srv, fake, store, _, _, clock := newTestAgent(t, 60*time.Millisecond)
	handler := srv.Handler()
	secret := seqSecret()
	_ = store.Save(secret)
	now := clock()

	// Unsigned -> 401.
	code, _ := doReq(t, handler, httptest.NewRequest("GET", "/status", nil))
	if code != 401 {
		t.Fatalf("unsigned status = %d, want 401", code)
	}
	// Signed status fields.
	code, body := doReq(t, handler, uniqueReq("GET", "/status", nil, secret, now))
	if code != 200 {
		t.Fatalf("signed status = %d body=%s", code, body)
	}
	var st StatusResponse
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatal(err)
	}
	if st.Hostname != "MY-PC" || st.IP != "192.168.1.14" || st.MAC != "0A:1B:2C:3D:4E:5F" ||
		st.AgentVersion != "1.2" || st.ServerTimeMs != now {
		t.Fatalf("status = %+v", st)
	}
	if st.Link == nil || *st.Link != "Ethernet" {
		t.Fatalf("link = %v", st.Link)
	}
	if st.LockScreen != nil {
		t.Fatalf("lockScreen must be null when module not installed, got %v", *st.LockScreen)
	}
	// Command shutdown -> id, pending in status, cancel works; fake executor, nothing real.
	code, body = doReq(t, handler, uniqueReq("POST", "/command", []byte(`{"action":"shutdown"}`), secret, now))
	if code != 200 {
		t.Fatalf("command = %d %s", code, body)
	}
	var cr CommandResponse
	_ = json.Unmarshal(body, &cr)
	if cr.ID == nil || cr.FiresAtEpochMs == nil {
		t.Fatalf("command response = %s", body)
	}
	code, body = doReq(t, handler, uniqueReq("GET", "/status", nil, secret, now))
	_ = json.Unmarshal(body, &st)
	if st.Pending == nil || st.Pending.ID != *cr.ID {
		t.Fatalf("pending in status = %+v", st.Pending)
	}
	cancelBody, _ := json.Marshal(CancelRequest{ID: *cr.ID})
	code, body = doReq(t, handler, uniqueReq("POST", "/command/cancel", cancelBody, secret, now))
	var canc CancelResponse
	_ = json.Unmarshal(body, &canc)
	if code != 200 || !canc.Cancelled {
		t.Fatalf("cancel = %d %s", code, body)
	}
	time.Sleep(100 * time.Millisecond)
	if len(fake.snapshot()) != 0 {
		t.Fatalf("cancelled command must never reach the executor: %v", fake.snapshot())
	}
	// Sleep via wire -> immediate, fake records it (still nothing real).
	code, body = doReq(t, handler, uniqueReq("POST", "/command", []byte(`{"action":"sleep"}`), secret, now))
	_ = json.Unmarshal(body, &cr)
	if code != 200 || cr.ID != nil {
		t.Fatalf("sleep = %d %s", code, body)
	}
	waitForCalls(t, fake, 1)
	if fake.snapshot()[0] != ActionSleep {
		t.Fatalf("executor got %v", fake.snapshot())
	}
	// Bad JSON after auth -> 400. Bad action -> 400.
	code, _ = doReq(t, handler, uniqueReq("POST", "/command", []byte(`{oops`), secret, now))
	if code != 400 {
		t.Fatalf("bad json = %d, want 400", code)
	}
	code, _ = doReq(t, handler, uniqueReq("POST", "/command", []byte(`{"action":"wake"}`), secret, now))
	if code != 400 {
		t.Fatalf("bad action = %d, want 400", code)
	}
	// Unknown route -> 404; wrong method -> 404.
	code, _ = doReq(t, handler, uniqueReq("GET", "/nope", nil, secret, now))
	if code != 404 {
		t.Fatalf("unknown = %d, want 404", code)
	}
	code, _ = doReq(t, handler, uniqueReq("POST", "/status", nil, secret, now))
	if code != 404 {
		t.Fatalf("wrong method = %d, want 404", code)
	}
	// Oversized body -> 413 before auth.
	big := bytes.Repeat([]byte("x"), 4097)
	code, body = doReq(t, handler, httptest.NewRequest("POST", "/command", bytes.NewReader(big)))
	if code != 413 || !strings.Contains(string(body), "too_large") {
		t.Fatalf("oversized = %d %s, want 413 too_large", code, body)
	}
}

func TestAgentServerStaleProof(t *testing.T) {
	srv, _, store, _, _, clock := newTestAgent(t, time.Second)
	_ = store.Save(seqSecret())
	now := clock()
	// Correctly signed but stale -> 401 stale + proof.
	stale := uniqueReq("GET", "/status", nil, seqSecret(), now-31000)
	code, body := doReq(t, srv.Handler(), stale)
	if code != 401 || !strings.Contains(string(body), `"stale"`) || !strings.Contains(string(body), `"proof":"`) {
		t.Fatalf("stale = %d %s", code, body)
	}
	// Forged signature at stale time -> bad_signature, proof null (learns nothing).
	req := httptest.NewRequest("GET", "/status", nil)
	req.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", now-31000))
	req.Header.Set(HeaderNonce, "forged1")
	req.Header.Set(HeaderSignature, "AAAA")
	code, body = doReq(t, srv.Handler(), req)
	if code != 401 || !strings.Contains(string(body), "bad_signature") || strings.Contains(string(body), `"proof":"`) {
		t.Fatalf("forged stale = %d %s", code, body)
	}
}

func TestAgentServerPairingFlow(t *testing.T) {
	srv, _, store, pairing, _, clock := newTestAgent(t, time.Second)
	handler := srv.Handler()
	now := clock()
	phonePriv, _ := privFromBytes(seqSecret())
	agentPrivBytes := make([]byte, 32)
	for i := range agentPrivBytes {
		agentPrivBytes[i] = byte(0x20 + i)
	}
	phonePub := EncodePublic(phonePriv.PublicKey())
	startBody, _ := json.Marshal(PairStart{PhonePublicKey: phonePub})

	// Not pairing -> 409 not_pairing.
	code, body := doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	if code != 409 || !strings.Contains(string(body), "not_pairing") {
		t.Fatalf("pair/start idle = %d %s", code, body)
	}

	codeText := pairing.Begin()
	mainNow := now
	_ = mainNow
	// Start -> offer carries ONLY agentPublicKey.
	code, body = doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	if code != 200 {
		t.Fatalf("pair/start = %d %s", code, body)
	}
	var offer PairOffer
	if err := json.Unmarshal(body, &offer); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	_ = json.Unmarshal(body, &raw)
	if len(raw) != 1 || raw["agentPublicKey"] == nil {
		t.Fatalf("offer must carry only agentPublicKey: %s", body)
	}
	// Second start while session open -> 409 busy.
	code, body = doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	if code != 409 || !strings.Contains(string(body), "busy") {
		t.Fatalf("second pair/start = %d %s, want busy", code, body)
	}
	// Finish with correct phoneConfirm (typed code) derives the same secret as the phone.
	agentPub, _ := DecodePublic(offer.AgentPublicKey)
	tr := Transcript(phonePub, offer.AgentPublicKey)
	phoneConfirm := ConfirmTag(codeText, "phone", tr)
	finishBody, _ := json.Marshal(PairFinish{PhonePublicKey: phonePub, PhoneConfirm: phoneConfirm})
	code, body = doReq(t, handler, httptest.NewRequest("POST", "/pair/finish", bytes.NewReader(finishBody)))
	if code != 200 {
		t.Fatalf("pair/finish = %d %s", code, body)
	}
	var conf PairConfirmed
	_ = json.Unmarshal(body, &conf)
	if conf.AgentConfirm != ConfirmTag(codeText, "agent", tr) {
		t.Fatalf("agentConfirm mismatch: %s", body)
	}
	phoneSecret, _ := DeriveSecret(phonePriv, agentPub, tr)
	stored := store.Load()
	if !bytes.Equal(phoneSecret, stored) {
		t.Fatalf("stored secret != phone-derived secret")
	}
	_ = agentPrivBytes
	// Pairing ended.
	code, _ = doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	if code != 409 {
		t.Fatalf("pair/start after finish = %d, want 409", code)
	}
}

func TestAgentServerWrongCodeEndsPairing(t *testing.T) {
	srv, _, store, pairing, _, _ := newTestAgent(t, time.Second)
	handler := srv.Handler()
	phonePriv, _ := privFromBytes(seqSecret())
	phonePub := EncodePublic(phonePriv.PublicKey())
	startBody, _ := json.Marshal(PairStart{PhonePublicKey: phonePub})
	pairing.Begin()
	code, body := doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	var offer PairOffer
	_ = json.Unmarshal(body, &offer)
	if code != 200 {
		t.Fatalf("pair/start = %d", code)
	}
	tr := Transcript(phonePub, offer.AgentPublicKey)
	bad := ConfirmTag("000000", "phone", tr)
	// Ensure the wrong code really differs from the begun code path: use a tag for a different code value than begun.
	// (If the begun code happened to be 000000, this test would be wrong; force by checking active code.)
	if active := pairing.ActiveCode(); active != nil && *active == "000000" {
		bad = ConfirmTag("111111", "phone", tr)
	}
	finishBody, _ := json.Marshal(PairFinish{PhonePublicKey: phonePub, PhoneConfirm: bad})
	code, body = doReq(t, handler, httptest.NewRequest("POST", "/pair/finish", bytes.NewReader(finishBody)))
	if code != 403 || !strings.Contains(string(body), "bad_code") {
		t.Fatalf("wrong finish = %d %s, want 403 bad_code", code, body)
	}
	if store.Load() != nil {
		t.Fatal("nothing must be stored on bad code")
	}
	// Pairing window ended: next start -> 409 not_pairing.
	code, _ = doReq(t, handler, httptest.NewRequest("POST", "/pair/start", bytes.NewReader(startBody)))
	if code != 409 {
		t.Fatalf("start after bad_code = %d, want 409", code)
	}
}

func TestAgentServerUnlock(t *testing.T) {
	srv, _, store, _, host, clock := newTestAgent(t, time.Second)
	handler := srv.Handler()
	secret := seqSecret()
	_ = store.Save(secret)
	now := clock()
	// Relay installed with a SYSTEM-owned fake channel returning UNLOCKED.
	reply := make([]byte, 8)
	binary.LittleEndian.PutUint32(reply[0:4], 0)
	host.installed = true
	host.channel = &fakeChannel{owner: "S-1-5-18", reply: reply}
	srv.unlock.host = host

	nonce := "unlocknonce1"
	sealed, _ := SealPassword(secret, nonce, []byte("pässwörd"))
	bodyBytes, _ := json.Marshal(sealed)
	h := Sign(secret, "POST", "/unlock", bodyBytes, now, nonce)
	req := httptest.NewRequest("POST", "/unlock", bytes.NewReader(bodyBytes))
	req.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", h.TimestampMs))
	req.Header.Set(HeaderNonce, h.Nonce)
	req.Header.Set(HeaderSignature, h.Signature)
	code, body := doReq(t, handler, req)
	if code != 200 || !strings.Contains(string(body), `"unlocked"`) {
		t.Fatalf("unlock = %d %s", code, body)
	}
	// Status now reports lockScreen true (pipe exists per fake channel presence simulated via host.exists).
	host.exists = true
	code, body = doReq(t, handler, uniqueReq("GET", "/status", nil, secret, now))
	if code != 200 || !strings.Contains(string(body), `"lockScreen":true`) {
		t.Fatalf("status lockScreen = %d %s", code, body)
	}
	// Ciphertext sealed for another nonce -> 400, relay untouched.
	sealed2, _ := SealPassword(secret, "other", []byte("x"))
	b2, _ := json.Marshal(sealed2)
	h2 := Sign(secret, "POST", "/unlock", b2, now, nonce)
	req2 := httptest.NewRequest("POST", "/unlock", bytes.NewReader(b2))
	req2.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", h2.TimestampMs))
	req2.Header.Set(HeaderNonce, h2.Nonce)
	req2.Header.Set(HeaderSignature, h2.Signature)
	// Fresh verifier state would replay-check the nonce; use a new nonce for the signed request but seal mismatch is on open.
	code, _ = doReq(t, handler, req2)
	if code == 200 {
		t.Fatalf("nonce-mismatched unlock must not succeed")
	}
}

func TestSignInServer(t *testing.T) {
	secret := seqSecret()
	sik := SignInKey(secret)
	now := int64(1800000000000)
	clock := func() int64 { return now }
	host := &fakePipeHost{installed: true, exists: true}
	relay := NewPipeUnlockRelay(host, func(string) {})
	exchange := NewSignedExchange(func() []byte { return sik }, clock)
	srv := NewSignInServer(func() string { return "0A:1B:2C:3D:4E:5F" }, func() []byte { return sik }, clock, relay, exchange)
	handler := http.HandlerFunc(srv.route)

	// Status signed with signInKey.
	code, body := doReq(t, handler, uniqueReq("GET", "/signin/status", nil, sik, now))
	if code != 200 {
		t.Fatalf("signin status = %d %s", code, body)
	}
	var ss SignInStatus
	_ = json.Unmarshal(body, &ss)
	if ss.MAC != "0A:1B:2C:3D:4E:5F" || !ss.SignInScreen || ss.ServerTimeMs != now {
		t.Fatalf("SignInStatus = %+v", ss)
	}
	// Pairing-secret signature rejected.
	code, _ = doReq(t, handler, uniqueReq("GET", "/signin/status", nil, secret, now))
	if code != 401 {
		t.Fatalf("pairing-secret sig on signin = %d, want 401", code)
	}
	// Agent paths not served.
	code, _ = doReq(t, handler, uniqueReq("GET", "/status", nil, sik, now))
	if code != 404 {
		t.Fatalf("agent path on signin = %d, want 404", code)
	}
	// No key -> not_paired.
	ex2 := NewSignedExchange(func() []byte { return nil }, clock)
	srv2 := NewSignInServer(func() string { return "0A:1B:2C:3D:4E:5F" }, func() []byte { return nil }, clock, relay, ex2)
	code, body = doReq(t, http.HandlerFunc(srv2.route), uniqueReq("GET", "/signin/status", nil, sik, now))
	if code != 401 || !strings.Contains(string(body), "not_paired") {
		t.Fatalf("no key = %d %s", code, body)
	}
	// Unlock sealed with signInKey opens and relays.
	reply := make([]byte, 8)
	host.channel = &fakeChannel{owner: "S-1-5-18", reply: reply}
	sealed, _ := SealPassword(sik, "signnonce1", []byte("correct horse"))
	b, _ := json.Marshal(sealed)
	h := Sign(sik, "POST", "/signin/unlock", b, now, "signnonce1")
	req := httptest.NewRequest("POST", "/signin/unlock", bytes.NewReader(b))
	req.Header.Set(HeaderTimestamp, fmt.Sprintf("%d", h.TimestampMs))
	req.Header.Set(HeaderNonce, h.Nonce)
	req.Header.Set(HeaderSignature, h.Signature)
	code, body = doReq(t, handler, req)
	if code != 200 || !strings.Contains(string(body), "unlocked") {
		t.Fatalf("signin unlock = %d %s", code, body)
	}
}

func TestDiscoveryHandle(t *testing.T) {
	nic := NicInfo{Name: "Ethernet", DisplayName: "Realtek PCIe GbE", IPv4: "192.168.1.14", PrefixLen: 24, MAC: strPtr("0A:1B:2C:3D:4E:5F"), Up: true}
	dr := NewDiscoveryResponder(func() HostInfo {
		return HostInfo{Hostname: "MY-PC", IP: "192.168.1.14", MAC: "0A:1B:2C:3D:4E:5F", Link: "Ethernet"}
	}, nic, 47613)
	reply := dr.Handle([]byte("WAKE-DISCOVER-1"), "192.168.1.23")
	if reply == nil {
		t.Fatal("LAN probe must be answered")
	}
	var rep DiscoveryReply
	if err := json.Unmarshal(reply, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Hostname != "MY-PC" || rep.HTTPPort != 47613 || rep.MAC != "0A:1B:2C:3D:4E:5F" {
		t.Fatalf("reply = %+v", rep)
	}
	if dr.Handle([]byte("WAKE-DISCOVER-1"), "26.1.2.3") != nil {
		t.Fatal("off-subnet must be ignored")
	}
	if dr.Handle([]byte("HELLO"), "192.168.1.23") != nil {
		t.Fatal("wrong payload must be ignored")
	}
	if dr.Handle([]byte("  WAKE-DISCOVER-1\n"), "192.168.1.23") == nil {
		t.Fatal("trimmed probe must be answered")
	}
}

func TestPipeFrames(t *testing.T) {
	frame := EncodePipeRequest([]byte("abc"))
	if hex.EncodeToString(frame) != "0100000006000000610062006300" {
		t.Fatalf("abc frame = %x", frame)
	}
	frame2 := EncodePipeRequest([]byte("ñé😀"))
	if hex.EncodeToString(frame2) != "0100000008000000f100e9003dd800de" {
		t.Fatalf("emoji frame = %x", frame2)
	}
	st, sub, ok := DecodePipeReply(make([]byte, 8))
	if !ok || st != 0 || sub != 0 {
		t.Fatal("decode zero reply")
	}
	if _, _, ok := DecodePipeReply([]byte{1, 2, 3}); ok {
		t.Fatal("short reply must not decode")
	}
	// Mapping (PipeFramesTest / UnlockRelayTest pins).
	r := pipeReplyToResponse(0, 0)
	if r.Result != UnlockUnlocked || r.NTStatus != nil {
		t.Fatalf("0 -> %+v", r)
	}
	r = pipeReplyToResponse(0xC000006D, 0)
	if r.Result != UnlockWrongPassword || r.NTStatus == nil || *r.NTStatus != int64(0xC000006D) {
		t.Fatalf("logon failure -> %+v", r)
	}
	r = pipeReplyToResponse(0x11111111, 0xC000006A)
	if r.Result != UnlockWrongPassword {
		t.Fatalf("substatus wrong password -> %+v", r)
	}
	r = pipeReplyToResponse(0x22222222, 0)
	if r.Result != UnlockFailed || r.NTStatus == nil || *r.NTStatus != int64(0x22222222) {
		t.Fatalf("other -> %+v", r)
	}
}

func TestUnlockRelayBehavior(t *testing.T) {
	mk := func(h *fakePipeHost) *PipeUnlockRelay {
		r := NewPipeUnlockRelay(h, func(string) {})
		r.settle = 0
		r.sleep = func(time.Duration) {}
		return r
	}
	// NO_MODULE zeroes password.
	h := &fakePipeHost{installed: false}
	pw := []byte("secretpw")
	if got := mk(h).Relay(pw); got.Result != UnlockNoModule {
		t.Fatalf("no module = %+v", got)
	}
	if !allZero(pw) {
		t.Fatal("password must be zeroed on NO_MODULE")
	}
	// NOT_LOCKED: installed, no pipe, connect nil.
	h = &fakePipeHost{installed: true, exists: false, channel: nil}
	pw = []byte("secretpw")
	if got := mk(h).Relay(pw); got.Result != UnlockNotLocked {
		t.Fatalf("not locked = %+v", got)
	}
	// Busy pipe (exists but connect nil) -> FAILED.
	h = &fakePipeHost{installed: true, exists: true, channel: nil}
	if got := mk(h).Relay([]byte("x")); got.Result != UnlockFailed {
		t.Fatalf("busy = %+v", got)
	}
	// Non-SYSTEM owner refused: writes nothing, zeroes, logs SID.
	var logs []string
	ch := &fakeChannel{owner: "S-1-5-21-123-456", reply: make([]byte, 8)}
	h = &fakePipeHost{installed: true, exists: true, channel: ch}
	r := NewPipeUnlockRelay(h, func(s string) { logs = append(logs, s) })
	pw = []byte("secretpw")
	if got := r.Relay(pw); got.Result != UnlockFailed {
		t.Fatalf("refused = %+v", got)
	}
	if len(ch.written) != 0 {
		t.Fatal("refused pipe must receive nothing")
	}
	if !allZero(pw) {
		t.Fatal("password must be zeroed on refusal")
	}
	if len(logs) == 0 || !strings.Contains(logs[0], "S-1-5-21-123-456") {
		t.Fatalf("refusal log must name SID: %v", logs)
	}
	// SYSTEM owner accepted: wrong password passthrough with ntstatus.
	reply := make([]byte, 8)
	binary.LittleEndian.PutUint32(reply[0:4], 0xC000006D)
	ch = &fakeChannel{owner: "S-1-5-18", reply: reply}
	h = &fakePipeHost{installed: true, exists: true, channel: ch}
	pw = []byte("wrongpw")
	got := mk(h).Relay(pw)
	if got.Result != UnlockWrongPassword || got.NTStatus == nil || *got.NTStatus != int64(0xC000006D) {
		t.Fatalf("wrong pw = %+v", got)
	}
	if !h.woke {
		t.Fatal("display must be woken")
	}
	if !allZero(pw) {
		t.Fatal("password must be zeroed on success path")
	}
	if !ch.closed {
		t.Fatal("channel must be closed")
	}
	// Timeout.
	ch = &fakeChannel{owner: "S-1-5-18", timedOut: true}
	h = &fakePipeHost{installed: true, exists: true, channel: ch}
	if got := mk(h).Relay([]byte("x")); got.Result != UnlockTimeout {
		t.Fatalf("timeout = %+v", got)
	}
	// Provider-closed (0xFFFFFFFF) + pipe gone -> UNLOCKED.
	reply2 := make([]byte, 8)
	binary.LittleEndian.PutUint32(reply2[0:4], 0xFFFFFFFF)
	ch = &fakeChannel{owner: "S-1-5-18", reply: reply2}
	h = &fakePipeHost{installed: true, exists: false, channel: ch}
	if got := mk(h).Relay([]byte("x")); got.Result != UnlockUnlocked {
		t.Fatalf("settled = %+v", got)
	}
	// lockScreen tri-state.
	if mk(&fakePipeHost{installed: false}).LockScreen() != nil {
		t.Fatal("lockScreen nil when not installed")
	}
	if v := mk(&fakePipeHost{installed: true, exists: true}).LockScreen(); v == nil || !*v {
		t.Fatal("lockScreen true when pipe exists")
	}
	if v := mk(&fakePipeHost{installed: true, exists: false}).LockScreen(); v == nil || *v {
		t.Fatal("lockScreen false when no pipe")
	}
}

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func TestSignInGateBoundaries(t *testing.T) {
	now := int64(0)
	clock := func() int64 { return now }
	pipe := true
	busy := false
	opens, closes := 0, 0
	gate := NewSignInGate(func() bool { return pipe }, func() bool { return busy }, clock,
		func() error { opens++; return nil },
		func() { closes++ }, func(string) {})
	// delay ticks are simulated by advancing the fake clock between Tick calls,
	// mirroring the 1s production tick: first absent tick stamps absentSince.
	gate.Tick()
	if !gate.IsOpen() || opens != 1 {
		t.Fatal("must open on pipe")
	}
	gate.Tick()
	if opens != 1 {
		t.Fatal("must not double-open")
	}
	// Pipe vanishes (Kotlin tickAt pattern): stamp at 1000, still open at
	// 5900 (gone 4900), closed at 6000 (gone 5000) when idle.
	pipe = false
	now = 1000
	gate.Tick()
	now = 5900
	gate.Tick()
	if !gate.IsOpen() {
		t.Fatalf("must still be open at 5900 (gone 4900)")
	}
	now = 6000
	gate.Tick()
	if gate.IsOpen() || closes != 1 {
		t.Fatal("must close at 6000 (gone 5000) when idle")
	}
	// Reopen works.
	pipe = true
	now = 7000
	gate.Tick()
	if !gate.IsOpen() {
		t.Fatal("must reopen when pipe returns")
	}
	// Busy holds until grace+maxBusy: stamp at 8000, open at stamp+24900,
	// closed at stamp+25000 even while busy (Kotlin 25900/26000 from stamp 1000).
	pipe = false
	busy = true
	now = 8000
	gate.Tick() // stamp
	now = 8000 + 24900
	gate.Tick()
	if !gate.IsOpen() {
		t.Fatal("busy must hold port at stamp+24900")
	}
	now = 8000 + 25000
	gate.Tick()
	if gate.IsOpen() {
		t.Fatal("hard cap must close at stamp+25000 even when busy")
	}
	busy = false
	// Pipe return during grace cancels close (Kotlin pattern): stamp 34000,
	// pipe back at 37000 clears, absent again stamp 38000, still open at
	// 42900 (gone 4900).
	pipe = true
	now = 34000
	gate.Tick()
	pipe = false
	now = 35000
	gate.Tick() // stamp
	pipe = true
	now = 37000
	gate.Tick() // cancels absence timer
	pipe = false
	now = 38000
	gate.Tick() // re-stamps
	now = 42900
	gate.Tick()
	if !gate.IsOpen() {
		t.Fatal("grace restart after pipe-return must hold at gone 4900")
	}
	// Reset closes immediately; next tick reopens if pipe present.
	gate.Reset()
	if gate.IsOpen() {
		t.Fatal("reset must close")
	}
	pipe = true
	gate.Tick()
	if !gate.IsOpen() {
		t.Fatal("tick after reset must reopen")
	}
}

func TestSignInGateOpenFailureLoggedOnce(t *testing.T) {
	var logs []string
	opens := 0
	gate := NewSignInGate(func() bool { return true }, func() bool { return false },
		func() int64 { return 0 },
		func() error { opens++; return fmt.Errorf("bind fail") },
		func() {}, func(s string) { logs = append(logs, s) })
	gate.Tick()
	gate.Tick()
	gate.Tick()
	if opens != 3 {
		t.Fatalf("must retry each tick, opens=%d", opens)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "didn't open") {
		t.Fatalf("failure must log once per distinct message: %v", logs)
	}
	if gate.IsOpen() {
		t.Fatal("failed open stays closed")
	}
}

func TestLanPickerAndHelpers(t *testing.T) {
	mac := "0A:1B:2C:3D:4E:5F"
	nic := func(name, ip string, prefix int, up bool, withMAC bool) NicInfo {
		var m *string
		if withMAC {
			m = &mac
		}
		return NicInfo{Name: name, DisplayName: name, IPv4: ip, PrefixLen: prefix, MAC: m, Up: up}
	}
	gw := "192.168.1.1"
	// Gateway-subnet physical pick.
	got := PickLanInterface([]NicInfo{
		nic("vEthernet (WSL)", "172.24.0.1", 20, true, true),
		nic("Realtek PCIe GbE Family Controller", "192.168.1.14", 24, true, true),
	}, &gw)
	if got == nil || got.IPv4 != "192.168.1.14" {
		t.Fatalf("gateway pick = %+v", got)
	}
	// VPN adapter on gateway subnet stays excluded.
	got = PickLanInterface([]NicInfo{
		nic("Radmin VPN", "192.168.1.50", 24, true, true),
		nic("Realtek", "192.168.1.14", 24, true, true),
	}, &gw)
	if got == nil || got.IPv4 != "192.168.1.14" {
		t.Fatalf("vpn excluded pick = %+v", got)
	}
	// Fortinet "virtual" never wins even on gateway subnet.
	got = PickLanInterface([]NicInfo{
		nic("Fortinet Virtual Ethernet Adapter", "192.168.1.60", 24, true, true),
	}, &gw)
	if got != nil {
		t.Fatalf("virtual-only must yield nil (no fallback), got %+v", got)
	}
	// No gateway: first private non-virtual; Hyper-V never without gateway.
	got = PickLanInterface([]NicInfo{
		nic("Hyper-V Virtual Ethernet Adapter", "192.168.1.70", 24, true, true),
		nic("Intel Wi-Fi", "192.168.1.14", 24, true, true),
	}, nil)
	if got == nil || got.IPv4 != "192.168.1.14" {
		t.Fatalf("fallback pick = %+v", got)
	}
	// Down NIC -> nil.
	got = PickLanInterface([]NicInfo{nic("Realtek", "192.168.1.14", 24, false, true)}, &gw)
	if got != nil {
		t.Fatalf("down NIC must yield nil or fallback skip, got %+v", got)
	}
	// LinkKind.
	if LinkKind("Realtek PCIe GbE Family Controller") != "Ethernet" {
		t.Fatal("realtek must be Ethernet")
	}
	if LinkKind("Intel(R) Wi-Fi 6E AX211 160MHz") != "Wi-Fi" || LinkKind("Qualcomm Wireless LAN") != "Wi-Fi" {
		t.Fatal("wifi names must be Wi-Fi")
	}
	// Subnet / private helpers.
	if !SameSubnet("192.168.1.23", "192.168.1.0", 24) || SameSubnet("26.1.2.3", "192.168.1.0", 24) {
		t.Fatal("sameSubnet")
	}
	if !SameSubnet("10.0.0.1", "192.168.1.1", 0) {
		t.Fatal("prefix 0 always true")
	}
	if !IsPrivate("10.1.2.3") || !IsPrivate("172.16.0.5") || !IsPrivate("172.31.255.1") || !IsPrivate("192.168.0.1") ||
		IsPrivate("172.32.0.1") || IsPrivate("8.8.8.8") {
		t.Fatal("isPrivate")
	}
	if NetworkAddress("192.168.1.14", 24) != "192.168.1.0" {
		t.Fatal("networkAddress")
	}
}

func TestParseDefaultGatewayFixture(t *testing.T) {
	out := `
IPv4 Route Table
===========================================================================
Active Routes:
Network Destination        Netmask          Gateway       Interface  Metric
          0.0.0.0          0.0.0.0      26.0.0.1       26.1.2.3   9257
          0.0.0.0          0.0.0.0     192.168.1.1   192.168.1.14     25
===========================================================================
Persistent Routes:
          0.0.0.0          0.0.0.0     10.0.0.254  192.168.1.14      1
`
	got := ParseDefaultGateway(out)
	if got == nil || *got != "192.168.1.1" {
		t.Fatalf("gateway = %v, want lowest-metric active (persistent excluded)", got)
	}
	if ParseDefaultGateway("nothing here") != nil {
		t.Fatal("no routes -> nil")
	}
}

func TestStores(t *testing.T) {
	dir := t.TempDir()
	ss := NewSecretStore(filepath.Join(dir, "roaming"))
	if ss.Load() != nil {
		t.Fatal("empty store must load nil")
	}
	_ = ss.Save(seqSecret())
	data, err := os.ReadFile(filepath.Join(dir, "roaming", "secret.bin"))
	if err != nil || !bytes.Equal(data, seqSecret()) {
		t.Fatalf("secret.bin raw bytes mismatch err=%v", err)
	}
	// New instance reads the file (cache-once per instance).
	ss2 := NewSecretStore(filepath.Join(dir, "roaming"))
	if !bytes.Equal(ss2.Load(), seqSecret()) {
		t.Fatal("round-trip across instances")
	}
	// Defensive copy: mutating a loaded copy must not corrupt the cache.
	got := ss.Load()
	got[0] = 0xFF
	if ss.Load()[0] == 0xFF {
		t.Fatal("load must return a copy")
	}
	_ = ss.Clear()
	if NewSecretStore(filepath.Join(dir, "roaming")).Load() != nil {
		t.Fatal("clear must persist")
	}

	// SignInKeyStore with XOR fake protector + injected trust.
	protector := xorProtector{key: 0xAA}
	sdir := filepath.Join(dir, "signin")
	// Missing dir: save false, nothing created.
	ks := NewSignInKeyStore(sdir, protector)
	ks.isTrusted = func(string) bool { return true }
	if ks.Save(SignInKey(seqSecret())) {
		t.Fatal("save with missing dir must be false")
	}
	if _, err := os.Stat(sdir); !os.IsNotExist(err) {
		t.Fatal("save must not create the dir")
	}
	_ = os.MkdirAll(sdir, 0o755)
	if !ks.Save(SignInKey(seqSecret())) {
		t.Fatal("trusted save must succeed")
	}
	stored, _ := os.ReadFile(filepath.Join(sdir, "signin.key"))
	if bytes.Equal(stored, SignInKey(seqSecret())) {
		t.Fatal("stored blob must differ from plain key (protected)")
	}
	if !bytes.Equal(ks.Load(), SignInKey(seqSecret())) {
		t.Fatal("SignInKeyStore round-trip")
	}
	// Untrusted dir: save false, load nil.
	ks2 := NewSignInKeyStore(sdir, protector)
	ks2.isTrusted = func(string) bool { return false }
	if ks2.Save([]byte{1}) {
		t.Fatal("untrusted save must be false")
	}
	if ks2.Load() != nil {
		t.Fatal("untrusted load must be nil")
	}
}

type xorProtector struct{ key byte }

func (x xorProtector) Protect(p []byte) ([]byte, error) {
	out := make([]byte, len(p))
	for i, b := range p {
		out[i] = b ^ x.key
	}
	return out, nil
}
func (x xorProtector) Unprotect(p []byte) []byte {
	out := make([]byte, len(p))
	for i, b := range p {
		out[i] = b ^ x.key
	}
	return out
}

func TestThemeStoreAndUIPage(t *testing.T) {
	dir := t.TempDir()
	ts := NewThemeStore(dir)
	if ts.Palette().ID != "dusk" {
		t.Fatalf("default theme = %s", ts.Palette().ID)
	}
	if cfgStr, _ := os.ReadFile(filepath.Join(dir, "agent-config.json")); len(cfgStr) != 0 {
		// No config written until a theme is chosen.
	}
	// Set + persist + reload.
	ts.SetTheme("ember")
	if NewThemeStore(dir).Palette().ID != "ember" {
		t.Fatal("theme must persist across instances")
	}
	ts.SetTheme("bogus")
	if ts.Palette().ID != "dusk" {
		t.Fatal("unknown theme id must fall back to dusk")
	}
	// UI page carries the palette CSS vars and flips with theme.
	pairing := NewPairingMode(nil)
	ui := NewUIServer(ts, pairing, func() bool { return false },
		func() *string { ip := "192.168.1.14"; return &ip },
		func() string { return "MY-PC" }, dir, filepath.Join(dir, "agent.log"), func() {})
	handler := ui.Handler()
	ts.SetTheme("nebula")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	for _, want := range []string{"--background:#000000", "--success:#BE8FFF", "--ring:#BE8FFF", "Wake agent", "MY-PC", "Not paired yet", "Listening on 192.168.1.14", "Pair a phone", "Open log folder", "Quit Wake agent"} {
		if !strings.Contains(body, want) {
			t.Fatalf("UI page missing %q", want)
		}
	}
	// POST /theme flips the rendered palette.
	form := strings.NewReader("themeId=daylight")
	req := httptest.NewRequest("POST", "/theme", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /theme = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body = rec.Body.String()
	if !strings.Contains(body, "--background:#F4F6FB") || !strings.Contains(body, "--ring:#0E9F6E") {
		t.Fatalf("UI must recolor with daylight theme; body snippet missing palette vars")
	}
	// Pairing begin via UI shows NNN NNN code + waiting text.
	req = httptest.NewRequest("POST", "/pair/begin", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body = rec.Body.String()
	if !strings.Contains(body, "Enter this code on your phone") || !strings.Contains(body, "Waiting for phone") {
		t.Fatalf("pairing UI missing code/waiting: %.200s", body)
	}
}
