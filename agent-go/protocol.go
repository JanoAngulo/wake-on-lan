package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// Ports (protocol/Ports.kt verbatim).
const (
	PortHTTP      = 47613
	PortDiscovery = 47614
	PortSignIn    = 47615
	PortWOL       = 9
)

// AgentVersion is wire-visible in /status and discovery replies (Kotlin "1.2").
const AgentVersion = "1.2"

const DiscoveryProbe = "WAKE-DISCOVER-1"

const (
	HeaderTimestamp = "X-Wake-Timestamp"
	HeaderNonce     = "X-Wake-Nonce"
	HeaderSignature = "X-Wake-Signature"
)

const (
	PathStatus        = "/status"
	PathCommand       = "/command"
	PathCommandCancel = "/command/cancel"
	PathUnlock        = "/unlock"
	PathPairStart     = "/pair/start"
	PathPairFinish    = "/pair/finish"
	PathSignInStatus  = "/signin/status"
	PathSignInUnlock  = "/signin/unlock"
)

// Action values (protocol Messages.kt).
type Action string

const (
	ActionShutdown Action = "shutdown"
	ActionReboot   Action = "reboot"
	ActionSleep    Action = "sleep"
	ActionLock     Action = "lock"
)

func (a Action) Valid() bool {
	switch a {
	case ActionShutdown, ActionReboot, ActionSleep, ActionLock:
		return true
	}
	return false
}

// UnlockResult values (protocol Unlock.kt).
type UnlockResult string

const (
	UnlockUnlocked      UnlockResult = "unlocked"
	UnlockWrongPassword UnlockResult = "wrong_password"
	UnlockNotLocked     UnlockResult = "not_locked"
	UnlockNoModule      UnlockResult = "no_module"
	UnlockTimeout       UnlockResult = "timeout"
	UnlockFailed        UnlockResult = "failed"
)

// Wire message types. Field order is the Kotlin declaration order; nullable
// fields have no omitempty so explicit JSON nulls are emitted like WakeJson.
type PendingCommand struct {
	ID             string `json:"id"`
	Action         Action `json:"action"`
	FiresAtEpochMs int64  `json:"firesAtEpochMs"`
}

type StatusResponse struct {
	Hostname      string          `json:"hostname"`
	IP            string          `json:"ip"`
	MAC           string          `json:"mac"`
	UptimeSeconds int64           `json:"uptimeSeconds"`
	AgentVersion  string          `json:"agentVersion"`
	ServerTimeMs  int64           `json:"serverTimeMs"`
	Pending       *PendingCommand `json:"pending"`
	Link          *string         `json:"link"`
	LockScreen    *bool           `json:"lockScreen"`
}

type CommandRequest struct {
	Action Action `json:"action"`
}

type CommandResponse struct {
	ID             *string `json:"id"`
	FiresAtEpochMs *int64  `json:"firesAtEpochMs"`
}

type CancelRequest struct {
	ID string `json:"id"`
}

type CancelResponse struct {
	Cancelled bool `json:"cancelled"`
}

type DiscoveryReply struct {
	Hostname     string `json:"hostname"`
	IP           string `json:"ip"`
	MAC          string `json:"mac"`
	HTTPPort     int    `json:"httpPort"`
	AgentVersion string `json:"agentVersion"`
}

// PairStart/PairFinish carry an optional themeId. The unchanged APK never
// sends it (no theme field exists in the Kotlin protocol); accepting it is
// the documented sync point for a future phone change. Unknown fields are
// ignored either way.
type PairStart struct {
	PhonePublicKey string `json:"phonePublicKey"`
	ThemeID        string `json:"themeId,omitempty"`
}

type PairOffer struct {
	AgentPublicKey string `json:"agentPublicKey"`
}

type PairFinish struct {
	PhonePublicKey string `json:"phonePublicKey"`
	PhoneConfirm   string `json:"phoneConfirm"`
	ThemeID        string `json:"themeId,omitempty"`
}

type PairConfirmed struct {
	AgentConfirm string `json:"agentConfirm"`
}

type ErrorBody struct {
	Error        string  `json:"error"`
	ServerTimeMs int64   `json:"serverTimeMs"`
	Proof        *string `json:"proof"`
}

type SignInStatus struct {
	MAC          string `json:"mac"`
	ServerTimeMs int64  `json:"serverTimeMs"`
	SignInScreen bool   `json:"signInScreen"`
}

type UnlockRequest struct {
	IV       string `json:"iv"`
	Password string `json:"password"`
}

type UnlockResponse struct {
	Result   UnlockResult `json:"result"`
	NTStatus *int64       `json:"ntstatus"`
}

// --- base64url / HMAC / SHA-256 helpers ---

var b64urlEnc = base64.RawURLEncoding

func b64urlEncode(b []byte) string { return b64urlEnc.EncodeToString(b) }

func b64urlDecode(s string) ([]byte, error) { return b64urlEnc.DecodeString(s) }

func hmacSHA256(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// --- MAC addresses (MacAddress.kt) ---

var hex12Re = regexp.MustCompile(`^[0-9A-Fa-f]{12}$`)

// ParseMac trims whitespace; separator count must be 0 or 5 (counting ':' and
// '-'); stripping separators must leave exactly 12 hex chars.
func ParseMac(input string) (string, bool) {
	trimmed := strings.TrimSpace(input)
	seps := strings.Count(trimmed, ":") + strings.Count(trimmed, "-")
	if seps != 0 && seps != 5 {
		return "", false
	}
	hexPart := strings.ReplaceAll(strings.ReplaceAll(trimmed, ":", ""), "-", "")
	if !hex12Re.MatchString(hexPart) {
		return "", false
	}
	upper := strings.ToUpper(hexPart)
	return upper[0:2] + ":" + upper[2:4] + ":" + upper[4:6] + ":" + upper[6:8] + ":" + upper[8:10] + ":" + upper[10:12], true
}

func macBytes(canonical string) []byte {
	parts := strings.Split(canonical, ":")
	out := make([]byte, 0, len(parts))
	for _, p := range parts {
		var v int
		fmt.Sscanf(p, "%02x", &v)
		out = append(out, byte(v))
	}
	return out
}

// MagicPacket: 6 x 0xFF then the MAC repeated 16 times (102 bytes).
// The agent never sends it (the phone does); kept for parity/tests.
func MagicPacket(canonical string) []byte {
	mb := macBytes(canonical)
	pkt := make([]byte, 6+16*len(mb))
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for k := 0; k < 16; k++ {
		copy(pkt[6+k*len(mb):], mb)
	}
	return pkt
}

// --- Signing (Signing.kt) ---

type SignedHeaders struct {
	TimestampMs int64
	Nonce       string
	Signature   string
}

type VerifyResult string

const (
	VerifyOK           VerifyResult = "ok"
	VerifyNotPaired    VerifyResult = "not_paired"
	VerifyStale        VerifyResult = "stale"
	VerifyReplay       VerifyResult = "replay"
	VerifyBadSignature VerifyResult = "bad_signature"
)

func NewNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return b64urlEncode(b)
}

func canonicalString(method, path string, timestampMs int64, nonce string, body []byte) []byte {
	s := strings.ToUpper(method) + "\n" + path + "\n" + fmt.Sprintf("%d", timestampMs) + "\n" + nonce + "\n" + sha256Hex(body)
	return []byte(s)
}

func Sign(secret []byte, method, path string, body []byte, nowMs int64, nonce string) SignedHeaders {
	sig := b64urlEncode(hmacSHA256(secret, canonicalString(method, path, nowMs, nonce, body)))
	return SignedHeaders{TimestampMs: nowMs, Nonce: nonce, Signature: sig}
}

func StaleProof(secret []byte, nonce string, serverTimeMs int64) string {
	return b64urlEncode(hmacSHA256(secret, []byte(fmt.Sprintf("stale\n%s\n%d", nonce, serverTimeMs))))
}

// RequestVerifier verifies in the strict Kotlin order:
// NOT_PAIRED > BAD_SIGNATURE > STALE (>30000ms) > REPLAY (60s memory).
// A failed signature or stale request never burns its nonce.
type RequestVerifier struct {
	secretFn func() []byte
	clock    func() int64
	maxSkew  int64

	mu   sync.Mutex
	seen map[string]int64
}

func NewRequestVerifier(secretFn func() []byte, clock func() int64) *RequestVerifier {
	return &RequestVerifier{secretFn: secretFn, clock: clock, maxSkew: 30000, seen: make(map[string]int64)}
}

func (v *RequestVerifier) Verify(method, path string, body []byte, h SignedHeaders) VerifyResult {
	key := v.secretFn()
	if key == nil {
		return VerifyNotPaired
	}
	expected := Sign(key, method, path, body, h.TimestampMs, h.Nonce).Signature
	if !hmac.Equal([]byte(expected), []byte(h.Signature)) {
		return VerifyBadSignature
	}
	now := v.clock()
	diff := now - h.TimestampMs
	if diff < 0 {
		diff = -diff
	}
	if diff > v.maxSkew {
		return VerifyStale
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for n, at := range v.seen {
		if now-at > 2*v.maxSkew {
			delete(v.seen, n)
		}
	}
	if _, dup := v.seen[h.Nonce]; dup {
		return VerifyReplay
	}
	v.seen[h.Nonce] = now
	return VerifyOK
}

// --- HKDF (Pairing.kt, RFC 5869; empty salt = 32 zero bytes) ---

func HKDFSHA256(ikm, salt, info []byte, length int) []byte {
	if len(salt) == 0 {
		salt = make([]byte, 32)
	}
	prk := hmacSHA256(salt, ikm)
	var out, block []byte
	counter := byte(1)
	for len(out) < length {
		data := append(append(append([]byte{}, block...), info...), counter)
		block = hmacSHA256(prk, data)
		out = append(out, block...)
		counter++
	}
	return out[:length]
}

// --- Pairing crypto (Pairing.kt) ---

func Transcript(phonePubB64, agentPubB64 string) []byte {
	return []byte("wake-pair-v1\n" + phonePubB64 + "\n" + agentPubB64)
}

func ConfirmTag(code, role string, transcript []byte) string {
	msg := append([]byte(role+"\n"), transcript...)
	return b64urlEncode(hmacSHA256([]byte(code), msg))
}

func EncodePublic(pub *ecdh.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	return b64urlEncode(der)
}

func DecodePublic(b64 string) (*ecdh.PublicKey, error) {
	der, err := b64urlDecode(b64)
	if err != nil {
		return nil, err
	}
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	pub, ok := key.(*ecdh.PublicKey)
	if !ok {
		return nil, fmt.Errorf("not an X25519 public key")
	}
	return pub, nil
}

func GenerateX25519() (*ecdh.PrivateKey, error) {
	return ecdh.X25519().GenerateKey(rand.Reader)
}

func privFromBytes(b []byte) (*ecdh.PrivateKey, error) {
	return ecdh.X25519().NewPrivateKey(b)
}

func DeriveSecret(ownPriv *ecdh.PrivateKey, peerPub *ecdh.PublicKey, transcript []byte) ([]byte, error) {
	shared, err := ownPriv.ECDH(peerPub)
	if err != nil {
		return nil, err
	}
	salt := sha256.Sum256(transcript)
	return HKDFSHA256(shared, salt[:], []byte("wake-secret-v1"), 32), nil
}

// --- Sign-in / unlock keys (SignIn.kt, Unlock.kt) ---

func SignInKey(secret []byte) []byte {
	return HKDFSHA256(secret, nil, []byte("wake-signin-v1"), 32)
}

func unlockKey(input []byte) []byte {
	return HKDFSHA256(input, nil, []byte("wake-unlock-v1"), 32)
}

func SealPassword(inputKey []byte, nonce string, password []byte) (UnlockRequest, error) {
	block, err := aes.NewCipher(unlockKey(inputKey))
	if err != nil {
		return UnlockRequest{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return UnlockRequest{}, err
	}
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return UnlockRequest{}, err
	}
	ct := gcm.Seal(nil, iv, password, []byte(nonce))
	return UnlockRequest{IV: b64urlEncode(iv), Password: b64urlEncode(ct)}, nil
}

// OpenPassword returns nil when malformed, wrong key or wrong nonce.
func OpenPassword(inputKey []byte, nonce string, req UnlockRequest) []byte {
	iv, err := b64urlDecode(req.IV)
	if err != nil || len(iv) != 12 {
		return nil
	}
	ct, err := b64urlDecode(req.Password)
	if err != nil {
		return nil
	}
	block, err := aes.NewCipher(unlockKey(inputKey))
	if err != nil {
		return nil
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil
	}
	pt, err := gcm.Open(nil, iv, ct, []byte(nonce))
	if err != nil {
		return nil
	}
	return pt
}
