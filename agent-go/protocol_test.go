package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Secret fixture from the Kotlin tests: ByteArray(32) { it.toByte() }.
func seqSecret() []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func TestHKDFRFC5869Case1(t *testing.T) {
	ikm := bytes.Repeat([]byte{0x0b}, 22)
	salt := make([]byte, 13)
	for i := range salt {
		salt[i] = byte(i)
	}
	info := make([]byte, 10)
	for i := range info {
		info[i] = byte(0xf0 + i)
	}
	okm := HKDFSHA256(ikm, salt, info, 42)
	want := "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865"
	if hex.EncodeToString(okm) != want {
		t.Fatalf("HKDF RFC5869 case1 = %x, want %s", okm, want)
	}
}

func TestGoldenSignatureBodyHashStaleProof(t *testing.T) {
	secret := seqSecret()
	body := []byte(`{"action":"shutdown"}`)
	if got := sha256Hex(body); got != "9fc11d89421ec5b3d50cdc4d9097868c9a5b86dc892c6376bb26c0679e38af25" {
		t.Fatalf("bodyHash = %s", got)
	}
	h := Sign(secret, "POST", "/command", body, 1793000000000, "bm9uY2Utb25l")
	if h.Signature != "gJaV5LAxw1vNortwZCg_Nv6JnpbMZ-U1zgR7HVlDCVs" {
		t.Fatalf("signature = %s", h.Signature)
	}
	if got := StaleProof(secret, "n9", 1793000000000); got != "4pS5G-YOdkVtd4xINmF0Lu9bow2QmappN_0AV4zGB6c" {
		t.Fatalf("staleProof = %s", got)
	}
}

func TestGoldenDerivedKeys(t *testing.T) {
	secret := seqSecret()
	if got := hex.EncodeToString(SignInKey(secret)); got != "7c345585e9c4df00901ea8f57416ca4ab98bc0fa2c1b39febfb79e2f797d0382" {
		t.Fatalf("signInKey = %s", got)
	}
	if got := hex.EncodeToString(unlockKey(secret)); got != "a6e833667b27ad1fd026bc797e9105923efc29a11f943b9f996dad704b751ee0" {
		t.Fatalf("unlockKey(secret) = %s", got)
	}
	if got := hex.EncodeToString(unlockKey(SignInKey(secret))); got != "97e863a7bcea4d830d2afb07f77827e8337bf8828856b8a945ce6b8bf4113f31" {
		t.Fatalf("unlockKey(signInKey) = %s", got)
	}
	if bytes.Equal(SignInKey(secret), secret) {
		t.Fatal("signInKey must differ from secret")
	}
}

func TestGoldenX25519Pairing(t *testing.T) {
	phonePrivBytes := seqSecret()
	agentPrivBytes := make([]byte, 32)
	for i := range agentPrivBytes {
		agentPrivBytes[i] = byte(0x20 + i)
	}
	phonePriv, err := privFromBytes(phonePrivBytes)
	if err != nil {
		t.Fatal(err)
	}
	agentPriv, err := privFromBytes(agentPrivBytes)
	if err != nil {
		t.Fatal(err)
	}
	phonePub := EncodePublic(phonePriv.PublicKey())
	agentPub := EncodePublic(agentPriv.PublicKey())
	if phonePub != "MCowBQYDK2VuAyEAj0DFrbaPJWJK5bIU6nZ6bslNgp09e14a0bpvPiE4KF8" {
		t.Fatalf("phonePub = %s", phonePub)
	}
	if agentPub != "MCowBQYDK2VuAyEANYBy1jZYgNGu6jKa35EhODhR7SGijjt16WXQ0s0WYlQ" {
		t.Fatalf("agentPub = %s", agentPub)
	}
	shared, err := phonePriv.ECDH(agentPriv.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(shared) != "9663aa1da97e848a914a436d04163dfbb89178f107f1b5b77ed3854203382854" {
		t.Fatalf("shared = %x", shared)
	}
	tr := Transcript(phonePub, agentPub)
	secPhone, err := DeriveSecret(phonePriv, agentPriv.PublicKey(), tr)
	if err != nil {
		t.Fatal(err)
	}
	secAgent, err := DeriveSecret(agentPriv, phonePriv.PublicKey(), tr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(secPhone, secAgent) {
		t.Fatal("both sides must derive the same secret")
	}
	if hex.EncodeToString(secPhone) != "06cf5c280593c497c5de6befcfb3eb29c06d2ee7debfb089ba730948f509139f" {
		t.Fatalf("derived = %x", secPhone)
	}
	if got := ConfirmTag("123456", "phone", tr); got != "v5tAAjStcTZ7vU11BqAefMZeECi3WWydoSxRmVYQPMU" {
		t.Fatalf("phone confirm = %s", got)
	}
	if got := ConfirmTag("123456", "agent", tr); got != "A0jXQyiaGKdzi_yvOz7hcfQeXjAWsYNEx1Tgf67xFoE" {
		t.Fatalf("agent confirm = %s", got)
	}
	if ConfirmTag("123456", "agent", tr) == ConfirmTag("123457", "agent", tr) {
		t.Fatal("code change must change tag")
	}
	if ConfirmTag("123456", "agent", tr) == ConfirmTag("123456", "phone", tr) {
		t.Fatal("role change must change tag")
	}
	// SPKI round-trip byte-identical.
	rt, err := DecodePublic(phonePub)
	if err != nil {
		t.Fatal(err)
	}
	if EncodePublic(rt) != phonePub {
		t.Fatal("SPKI round-trip mismatch")
	}
}

func TestVerifierOrderAndWindows(t *testing.T) {
	secret := seqSecret()
	now := int64(1793000000000)
	clock := func() int64 { return now }
	body := []byte(`{"action":"shutdown"}`)

	// No secret -> NOT_PAIRED.
	v := NewRequestVerifier(func() []byte { return nil }, clock)
	h := Sign(secret, "POST", "/command", body, now, "n1")
	if v.Verify("POST", "/command", body, h) != VerifyNotPaired {
		t.Fatal("expected NOT_PAIRED")
	}

	v = NewRequestVerifier(func() []byte { return secret }, clock)
	// Tampered body -> BAD_SIGNATURE, nonce not burned.
	if v.Verify("POST", "/command", []byte(`{"action":"reboot"}`), h) != VerifyBadSignature {
		t.Fatal("expected BAD_SIGNATURE for tampered body")
	}
	// Tampered path -> BAD_SIGNATURE.
	if v.Verify("POST", "/command/cancel", body, h) != VerifyBadSignature {
		t.Fatal("expected BAD_SIGNATURE for tampered path")
	}
	// Correct retry with same nonce passes (not burned).
	if v.Verify("POST", "/command", body, h) != VerifyOK {
		t.Fatalf("expected OK on retry, nonce must not be burned")
	}
	// Replay.
	if v.Verify("POST", "/command", body, h) != VerifyReplay {
		t.Fatal("expected REPLAY")
	}
	// After 61s the nonce is accepted again.
	now += 61000
	if v.Verify("POST", "/command", body, Sign(secret, "POST", "/command", body, now, "n1")) != VerifyOK {
		t.Fatal("expected OK after 61s")
	}

	// Stale boundaries: now-31000 stale, now-29000 OK, forged stale learns nothing.
	now = 1793000000000
	v2 := NewRequestVerifier(func() []byte { return secret }, clock)
	staleH := Sign(secret, "POST", "/command", body, now-31000, "n2")
	if v2.Verify("POST", "/command", body, staleH) != VerifyStale {
		t.Fatal("expected STALE at -31000")
	}
	// Stale does not burn the nonce.
	if v2.Verify("POST", "/command", body, staleH) != VerifyStale {
		t.Fatal("stale retry must still be STALE not REPLAY")
	}
	okH := Sign(secret, "POST", "/command", body, now-29000, "n3")
	if v2.Verify("POST", "/command", body, okH) != VerifyOK {
		t.Fatal("expected OK at -29000")
	}
	forged := SignedHeaders{TimestampMs: now - 31000, Nonce: "n4", Signature: "AAAA"}
	if v2.Verify("POST", "/command", body, forged) != VerifyBadSignature {
		t.Fatal("forged stale must be BAD_SIGNATURE (signature first)")
	}
	// Exactly 30000 passes.
	edge := Sign(secret, "POST", "/command", body, now-30000, "n5")
	if v2.Verify("POST", "/command", body, edge) != VerifyOK {
		t.Fatal("expected OK at exactly -30000")
	}
}

func TestStaleProofSensitivity(t *testing.T) {
	base := StaleProof(seqSecret(), "n9", 1793000000000)
	zero := make([]byte, 32)
	if StaleProof(zero, "n9", 1793000000000) == base {
		t.Fatal("secret change must change proof")
	}
	if StaleProof(seqSecret(), "n9", 1793000000001) == base {
		t.Fatal("time change must change proof")
	}
	if StaleProof(seqSecret(), "n8", 1793000000000) == base {
		t.Fatal("nonce change must change proof")
	}
}

func TestMagicPacketAndMac(t *testing.T) {
	pkt := MagicPacket("0A:1B:2C:3D:4E:5F")
	if len(pkt) != 102 {
		t.Fatalf("magic packet len = %d", len(pkt))
	}
	for i := 0; i < 6; i++ {
		if pkt[i] != 0xFF {
			t.Fatalf("byte %d = %x, want FF", i, pkt[i])
		}
	}
	for k := 0; k < 16; k++ {
		want := []byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E, 0x5F}
		if !bytes.Equal(pkt[6+k*6:6+(k+1)*6], want) {
			t.Fatalf("repeat %d mismatch: %x", k, pkt[6+k*6:6+(k+1)*6])
		}
	}
	for _, good := range []string{"0a:1b:2c:3d:4e:5f", "0A-1B-2C-3D-4E-5F", "0a1b2c3d4e5f", " 0A:1B:2C:3D:4E:5F "} {
		got, ok := ParseMac(good)
		if !ok || got != "0A:1B:2C:3D:4E:5F" {
			t.Fatalf("parseMac(%q) = %q,%v", good, got, ok)
		}
	}
	for _, bad := range []string{"0A:1B:2C:3D:4E", "GG:1B:2C:3D:4E:5F", "", "0A:1B:2C:3D:4E:5F:11"} {
		if _, ok := ParseMac(bad); ok {
			t.Fatalf("parseMac(%q) must reject", bad)
		}
	}
}

func TestMessageRoundTrips(t *testing.T) {
	// CommandRequest(SHUTDOWN) encodes exactly {"action":"shutdown"}.
	data, _ := json.Marshal(CommandRequest{Action: ActionShutdown})
	if string(data) != `{"action":"shutdown"}` {
		t.Fatalf("CommandRequest encode = %s", data)
	}
	// StatusResponse round-trip with pending (MessagesTest fixture).
	link := "Ethernet"
	st := StatusResponse{
		Hostname: "MY-PC", IP: "192.168.1.14", MAC: "0A:1B:2C:3D:4E:5F",
		UptimeSeconds: 8040, AgentVersion: "1.0", ServerTimeMs: 1793000000000,
		Pending: &PendingCommand{ID: "c1", Action: ActionReboot, FiresAtEpochMs: 1793000003000},
		Link:    &link,
	}
	data, _ = json.Marshal(st)
	var back StatusResponse
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Hostname != "MY-PC" || back.Pending == nil || back.Pending.ID != "c1" ||
		back.Pending.Action != ActionReboot || back.Pending.FiresAtEpochMs != 1793000003000 {
		t.Fatalf("StatusResponse round-trip mismatch: %+v", back)
	}
	// Nullable fields emit explicit nulls.
	if !strings.Contains(string(data), `"pending":{"id":"c1"`) {
		t.Fatalf("pending shape: %s", data)
	}
	empty, _ := json.Marshal(CommandResponse{})
	if string(empty) != `{"id":null,"firesAtEpochMs":null}` {
		t.Fatalf("CommandResponse nulls = %s", empty)
	}
	// DiscoveryReply decode ignores unknown keys (extra:true).
	var dr DiscoveryReply
	err := json.Unmarshal([]byte(`{"hostname":"MY-PC","ip":"192.168.1.14","mac":"0A:1B:2C:3D:4E:5F","httpPort":47613,"agentVersion":"1.0","extra":true}`), &dr)
	if err != nil {
		t.Fatal(err)
	}
	if dr.Hostname != "MY-PC" || dr.HTTPPort != 47613 || dr.AgentVersion != "1.0" {
		t.Fatalf("DiscoveryReply decode = %+v", dr)
	}
	// SignInStatus round-trip.
	ss := SignInStatus{MAC: "0A:1B:2C:3D:4E:5F", ServerTimeMs: 1800000000000, SignInScreen: true}
	data, _ = json.Marshal(ss)
	var ssBack SignInStatus
	if err := json.Unmarshal(data, &ssBack); err != nil || ssBack != ss {
		t.Fatalf("SignInStatus round-trip = %+v err=%v", ssBack, err)
	}
	// UnlockResponse JSON contains wrong_password.
	nt := int64(3221225581)
	data, _ = json.Marshal(UnlockResponse{Result: UnlockWrongPassword, NTStatus: &nt})
	if !strings.Contains(string(data), `"wrong_password"`) {
		t.Fatalf("UnlockResponse = %s", data)
	}
	// StatusResponse JSON without lockScreen decodes with lockScreen == nil.
	var st2 StatusResponse
	if err := json.Unmarshal([]byte(`{"hostname":"H","ip":"1.2.3.4","mac":"0A:1B:2C:3D:4E:5F","uptimeSeconds":1,"agentVersion":"1.2","serverTimeMs":5}`), &st2); err != nil {
		t.Fatal(err)
	}
	if st2.LockScreen != nil {
		t.Fatal("lockScreen must decode nil when absent")
	}
	if PortHTTP != 47613 || PortDiscovery != 47614 || PortSignIn != 47615 || PortWOL != 9 {
		t.Fatal("port constants drifted")
	}
}

func TestSealOpenPassword(t *testing.T) {
	secret := seqSecret()
	other := make([]byte, 32)
	for i := range other {
		other[i] = byte(i + 1)
	}
	// signInKey sealing: opens only with signInKey, pairing-secret sig fails there.
	sik := SignInKey(secret)
	req, err := SealPassword(sik, "bm9uY2Utb25l", []byte("correct horse"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(OpenPassword(sik, "bm9uY2Utb25l", req)); got != "correct horse" {
		t.Fatalf("open with signInKey = %q", got)
	}
	if OpenPassword(secret, "bm9uY2Utb25l", req) != nil {
		t.Fatal("must not open with raw secret")
	}
	// Nonce binding + UTF-8 password (UnlockTest: "pässwörd", nonce n1/n2).
	req2, _ := SealPassword(secret, "n1", []byte("pässwörd"))
	if got := string(OpenPassword(secret, "n1", req2)); got != "pässwörd" {
		t.Fatalf("utf8 round-trip = %q", got)
	}
	if OpenPassword(secret, "n2", req2) != nil {
		t.Fatal("wrong nonce must fail")
	}
	if OpenPassword(other, "n1", req2) != nil {
		t.Fatal("wrong secret must fail")
	}
	raw, _ := b64urlDecode(req2.Password)
	raw[0] ^= 1
	tampered := UnlockRequest{IV: req2.IV, Password: b64urlEncode(raw)}
	if OpenPassword(secret, "n1", tampered) != nil {
		t.Fatal("tampered ciphertext must fail")
	}
	if OpenPassword(secret, "n1", UnlockRequest{IV: req2.IV, Password: "!!"}) != nil {
		t.Fatal("bad b64 password must fail")
	}
	if OpenPassword(secret, "n1", UnlockRequest{IV: "AAAA", Password: req2.Password}) != nil {
		t.Fatal("bad IV must fail")
	}
	// Pairing-secret signature fails under signInKey (SignInTest).
	body := []byte(`{"action":"shutdown"}`)
	h := Sign(secret, "POST", PathSignInUnlock, body, 1800000000000, "bm9uY2Utb25l")
	v := NewRequestVerifier(func() []byte { return sik }, func() int64 { return 1800000000000 })
	if v.Verify("POST", PathSignInUnlock, body, h) != VerifyBadSignature {
		t.Fatal("pairing-secret signature must fail under signInKey")
	}
}

func TestNewNonceShape(t *testing.T) {
	re := regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		n := NewNonce()
		if !re.MatchString(n) {
			t.Fatalf("nonce %q shape", n)
		}
		if seen[n] {
			t.Fatal("nonce repeat")
		}
		seen[n] = true
	}
}

func TestPairingCodeFormatAndTTL(t *testing.T) {
	re := regexp.MustCompile(`^\d{6}$`)
	pm := NewPairingMode(nil)
	for i := 0; i < 50; i++ {
		if !re.MatchString(pm.Begin()) {
			t.Fatal("code format")
		}
	}
	// TTL boundary with fake clock: alive +119999, gone +120000.
	now := int64(1000000)
	pm2 := NewPairingMode(func() int64 { return now })
	code := pm2.Begin()
	if pm2.ActiveCode() == nil || *pm2.ActiveCode() != code {
		t.Fatal("active at begin")
	}
	now += 119999
	if pm2.ActiveCode() == nil {
		t.Fatal("must be alive at +119999")
	}
	now += 1
	if pm2.ActiveCode() != nil {
		t.Fatal("must be gone at +120000")
	}
	pm2.Begin()
	pm2.End()
	if pm2.ActiveCode() != nil {
		t.Fatal("end must clear")
	}
}
