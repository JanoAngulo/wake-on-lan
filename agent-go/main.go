package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func jsonDecode(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// Config resolves env overrides, defaulting to upstream (Kotlin) values.
//
//	WAKE_AGENT_PORT_BASE   default 47613 -> HTTP=base, discovery=base+1,
//	                       signin=base+2, loopback UI=base+3
//	WAKE_AGENT_UI_PORT     explicit loopback UI port override
//	WAKE_AGENT_DATA_DIR    replaces %LOCALAPPDATA%\Wake (logs/lock/config)
//	WAKE_AGENT_ROAMING_DIR replaces %APPDATA%\Wake (secret.bin)
//	WAKE_AGENT_SIGNIN_DIR  replaces %ProgramData%\Wake\signin (signin.key)
//	WAKE_AGENT_THEME       initial theme id (else persisted config, else dusk)
//	WAKE_AGENT_LOG_DIR     sign-in log dir override (signin mode)
type Config struct {
	HTTPPort      int
	DiscoveryPort int
	SignInPort    int
	UIPort        int
	DataDir       string
	RoamingDir    string
	SignInDir     string
	LogDir        string // sign-in mode logs
	ThemeID       string
}

func envInt(name string, def int) int {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return def
}

func localAppDataWake() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = home
	}
	return filepath.Join(base, "Wake")
}

func roamingWake() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		return localAppDataWake()
	}
	return filepath.Join(base, "Wake")
}

func programDataWake() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "Wake")
}

func LoadConfig() Config {
	base := envInt("WAKE_AGENT_PORT_BASE", PortHTTP)
	cfg := Config{
		HTTPPort:      base,
		DiscoveryPort: base + 1,
		SignInPort:    base + 2,
		UIPort:        envInt("WAKE_AGENT_UI_PORT", base+3),
		DataDir:       localAppDataWake(),
		RoamingDir:    roamingWake(),
		SignInDir:     filepath.Join(programDataWake(), "signin"),
		LogDir:        filepath.Join(programDataWake(), "logs"),
		ThemeID:       strings.TrimSpace(os.Getenv("WAKE_AGENT_THEME")),
	}
	if v := os.Getenv("WAKE_AGENT_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("WAKE_AGENT_ROAMING_DIR"); v != "" {
		cfg.RoamingDir = v
	}
	if v := os.Getenv("WAKE_AGENT_SIGNIN_DIR"); v != "" {
		cfg.SignInDir = v
	}
	if v := os.Getenv("WAKE_AGENT_LOG_DIR"); v != "" {
		cfg.LogDir = v
	}
	return cfg
}

// Listeners owns one generation of (agent HTTP + discovery) bound to a NIC.
type Listeners struct {
	nic       NicInfo
	server    *http.Server
	discovery *DiscoveryResponder
	addr      string
}

func (l *Listeners) Stop() {
	if l.discovery != nil {
		l.discovery.Stop()
	}
	if l.server != nil {
		_ = l.server.Close()
	}
}

type agentRuntime struct {
	cfg       Config
	log       *Logger
	store     *SecretStore
	keys      *SignInKeyStore
	pairing   *PairingMode
	scheduler *CommandScheduler
	unlock    *PipeUnlockRelay
	themes    *ThemeStore
	verifier  *RequestVerifier

	mu        sync.Mutex
	nic       *NicInfo
	listeners *Listeners
}

func (rt *agentRuntime) info() HostInfo {
	rt.mu.Lock()
	nic := rt.nic
	rt.mu.Unlock()
	if nic == nil {
		return HostInfo{Hostname: Hostname(), IP: "", MAC: "", Link: "Ethernet"}
	}
	mac := ""
	if nic.MAC != nil {
		mac = *nic.MAC
	}
	return HostInfo{Hostname: Hostname(), IP: nic.IPv4, MAC: mac, Link: LinkKind(nic.DisplayName)}
}

func (rt *agentRuntime) onPaired() {
	rt.log.Log("paired with phone")
	SyncSignInKey(rt.store.Load(), rt.keys)
}

func (rt *agentRuntime) refreshListeners() {
	nic := PickSystemLan()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if nic == nil {
		if rt.listeners != nil {
			rt.log.Log("LAN adapter gone; stopping listeners")
			rt.listeners.Stop()
			rt.listeners = nil
		}
		rt.nic = nil
		return
	}
	if rt.listeners != nil && rt.listeners.nic.IPv4 == nic.IPv4 {
		return
	}
	if rt.listeners != nil {
		rt.listeners.Stop()
		rt.listeners = nil
	}
	l, err := rt.startListeners(*nic)
	if err != nil {
		rt.log.Log(fmt.Sprintf("failed to start on %s: %v", nic.IPv4, err))
		rt.nic = nil
		return
	}
	rt.listeners = l
	rt.nic = nic
}

func (rt *agentRuntime) startListeners(nic NicInfo) (*Listeners, error) {
	infoFn := func() HostInfo { return rt.infoFor(nic) }
	exchange := NewSignedExchangeWithVerifier(rt.verifier, rt.store.Load, nowMs)
	agent := NewAgentServer(infoFn, rt.scheduler, rt.store, rt.pairing, nowMs, rt.onPaired, exchange, rt.unlock)
	agent.onTheme = func(id string) {
		if ValidThemeID(id) {
			rt.themes.SetTheme(id)
		}
	}
	addr := net.JoinHostPort(nic.IPv4, strconv.Itoa(rt.cfg.HTTPPort))
	srv := &http.Server{
		Addr:              addr,
		Handler:           agent.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	disc := NewDiscoveryResponder(infoFn, nic, rt.cfg.HTTPPort)
	if err := disc.Start(rt.cfg.DiscoveryPort); err != nil {
		_ = ln.Close()
		return nil, err
	}
	go func() { _ = srv.Serve(ln) }()
	rt.log.Log(fmt.Sprintf("listening on %s:%d, discovery on %d", nic.IPv4, rt.cfg.HTTPPort, rt.cfg.DiscoveryPort))
	return &Listeners{nic: nic, server: srv, discovery: disc, addr: addr}, nil
}

// infoFor pins the NIC a listener generation was built for.
func (rt *agentRuntime) infoFor(nic NicInfo) HostInfo {
	mac := ""
	if nic.MAC != nil {
		mac = *nic.MAC
	}
	return HostInfo{Hostname: Hostname(), IP: nic.IPv4, MAC: mac, Link: LinkKind(nic.DisplayName)}
}

func (rt *agentRuntime) currentAddr() *string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.nic == nil {
		return nil
	}
	ip := rt.nic.IPv4
	return &ip
}

func runAgent(cfg Config, pairHeadless bool) int {
	_ = os.MkdirAll(cfg.DataDir, 0o755)
	log := NewLogger(filepath.Join(cfg.DataDir, "agent.log"))
	defer log.Close()

	lock, ok := TryLockFile(filepath.Join(cfg.DataDir, "agent.lock"))
	if !ok {
		log.Log("another agent is already running; exiting")
		return 0
	}
	defer lock.Close()

	themes := NewThemeStore(cfg.DataDir)
	if cfg.ThemeID != "" && ValidThemeID(cfg.ThemeID) {
		themes.SetTheme(cfg.ThemeID)
	}

	store := NewSecretStore(cfg.RoamingDir)
	keys := NewSignInKeyStore(cfg.SignInDir, NewDPAPIProtector())
	if secret := store.Load(); secret != nil {
		SyncSignInKey(secret, keys)
	} else {
		SyncSignInKey(nil, keys)
	}

	pairing := NewPairingMode(nowMs)
	power := NewWindowsPowerExecutor(log.Log)
	scheduler := NewCommandScheduler(power, nowMs, 3000*time.Millisecond)
	scheduler.onError = func(err error) { log.Log(fmt.Sprintf("power action failed: %v", err)) }
	unlock := NewPipeUnlockRelay(NewWindowsPipeHost(), log.Log)
	verifier := NewRequestVerifier(store.Load, nowMs)

	rt := &agentRuntime{cfg: cfg, log: log, store: store, keys: keys, pairing: pairing,
		scheduler: scheduler, unlock: unlock, themes: themes, verifier: verifier}

	log.Log(fmt.Sprintf("agent %s starting", AgentVersion))
	if pairHeadless {
		code := pairing.Begin()
		log.Log(fmt.Sprintf("pairing code: %s", code))
	}

	// Loopback status/theme web UI (console-agent surface).
	ui := NewUIServer(themes, pairing,
		func() bool { return store.Load() != nil },
		rt.currentAddr, Hostname,
		cfg.DataDir, filepath.Join(cfg.DataDir, "agent.log"),
		func() { os.Exit(0) })
	uiAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.UIPort))
	uiSrv := &http.Server{Addr: uiAddr, Handler: ui.Handler()}
	if ln, err := net.Listen("tcp", uiAddr); err == nil {
		go func() { _ = uiSrv.Serve(ln) }()
		log.Log(fmt.Sprintf("status page on http://%s/", uiAddr))
	} else {
		log.Log(fmt.Sprintf("status page unavailable: %v", err))
	}
	defer uiSrv.Close()

	rt.refreshListeners()
	defer func() {
		rt.mu.Lock()
		if rt.listeners != nil {
			rt.listeners.Stop()
		}
		rt.mu.Unlock()
	}()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Log(fmt.Sprintf("refresh failed: %v", r))
				}
			}()
			rt.refreshListeners()
		}()
	}
	return 0
}

func runSignIn(cfg Config) int {
	// Log dir must pre-exist (installer creates it with the right ACL).
	info, err := os.Stat(cfg.LogDir)
	if err != nil || !info.IsDir() {
		fmt.Fprintln(os.Stderr, "sign-in log dir missing:", cfg.LogDir)
		return 1
	}
	log := NewLogger(filepath.Join(cfg.LogDir, "signin.log"))
	defer log.Close()
	lock, ok := TryLockFile(filepath.Join(cfg.LogDir, "signin.lock"))
	if !ok {
		return 0
	}
	defer lock.Close()

	log.Log(fmt.Sprintf("sign-in %s starting", AgentVersion))
	keys := NewSignInKeyStore(cfg.SignInDir, NewDPAPIProtector())
	host := NewWindowsPipeHost()
	relay := NewPipeUnlockRelay(host, func(msg string) {
		// Results-only wrapper: passwords never reach the log.
		if strings.HasPrefix(msg, "unlock: refused") || strings.HasPrefix(msg, "unlock: relay failed") {
			log.Log(msg)
		}
	})
	verifier := NewRequestVerifier(keys.Load, nowMs)
	exchange := NewSignedExchangeWithVerifier(verifier, keys.Load, nowMs)

	var mu sync.Mutex
	var server *SignInServer
	var nicPtr *NicInfo
	var lastPipe *bool

	openServer := func() error {
		mu.Lock()
		defer mu.Unlock()
		if nicPtr == nil {
			n := PickSystemLan()
			if n == nil {
				return fmt.Errorf("no LAN adapter")
			}
			nicPtr = n
		}
		macFn := func() string {
			if nicPtr != nil && nicPtr.MAC != nil {
				return *nicPtr.MAC
			}
			return ""
		}
		srv := NewSignInServer(macFn, keys.Load, nowMs, relay, exchange)
		server = srv
		addr := net.JoinHostPort(nicPtr.IPv4, strconv.Itoa(cfg.SignInPort))
		go func() { _ = srv.ListenAndServe(addr) }()
		// Give ListenAndServe a moment to bind inside the goroutine; bind
		// failures surface on the next tick as a failed open retry.
		log.Log(fmt.Sprintf("open on %s:%d", nicPtr.IPv4, cfg.SignInPort))
		return nil
	}
	closeServer := func() {
		mu.Lock()
		defer mu.Unlock()
		if server != nil {
			server.Shutdown()
			server = nil
		}
		log.Log("closed")
	}
	inFlight := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return server != nil && server.Busy()
	}
	gate := NewSignInGate(host.PipeExists, inFlight, nowMs, openServer, closeServer, log.Log)

	refreshAdapter := func() {
		n := PickSystemLan()
		mu.Lock()
		oldIP := ""
		if nicPtr != nil {
			oldIP = nicPtr.IPv4
		}
		newIP := ""
		if n != nil {
			newIP = n.IPv4
		}
		if newIP != oldIP {
			nicPtr = n
			gate.Reset()
			if n == nil {
				log.Log("LAN adapter gone")
			} else {
				log.Log(fmt.Sprintf("LAN adapter %s", n.IPv4))
			}
		}
		mu.Unlock()
	}

	refreshAdapter()
	gate.Tick()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	adapterTicker := time.NewTicker(30 * time.Second)
	defer adapterTicker.Stop()
	for {
		select {
		case <-ticker.C:
			pipe := host.PipeExists()
			if lastPipe == nil || *lastPipe != pipe {
				log.Log(fmt.Sprintf("pipe=%v", pipe))
				p := pipe
				lastPipe = &p
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Log(fmt.Sprintf("tick failed: %v", r))
					}
				}()
				gate.Tick()
			}()
		case <-adapterTicker.C:
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Log(fmt.Sprintf("refresh failed: %v", r))
					}
				}()
				refreshAdapter()
			}()
		}
	}
}

func main() {
	cfg := LoadConfig()
	args := os.Args[1:]
	has := func(flag string) bool {
		for _, a := range args {
			if a == flag {
				return true
			}
		}
		return false
	}
	if has("--help") || has("-h") {
		fmt.Println("wake-agent [--pair] [--signin]")
		fmt.Println("  (default)  console agent: HTTP+discovery on LAN, status page on 127.0.0.1")
		fmt.Println("  --pair     begin pairing at startup (code logged; also via the status page)")
		fmt.Println("  --signin   pre-login sign-in program (port 47615, gated by the unlock pipe)")
		fmt.Println("env: WAKE_AGENT_PORT_BASE, WAKE_AGENT_UI_PORT, WAKE_AGENT_DATA_DIR,")
		fmt.Println("     WAKE_AGENT_ROAMING_DIR, WAKE_AGENT_SIGNIN_DIR, WAKE_AGENT_LOG_DIR, WAKE_AGENT_THEME")
		return
	}
	if has("--signin") {
		os.Exit(runSignIn(cfg))
	}
	os.Exit(runAgent(cfg, has("--pair")))
}
