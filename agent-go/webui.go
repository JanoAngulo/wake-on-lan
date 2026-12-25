package main

import (
	"fmt"
	"html/template"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
)

// Status web UI (loopback only). This is the Go agent's user-visible surface
// in place of the Kotlin AWT tray: same texts (Wake agent / Paired with
// phone / Listening on <ip> / Pair a phone… / Open log folder / Quit Wake
// agent) and same pairing-code display (NNN NNN + Waiting for phone…), with
// CSS variables driven by the selected phone theme palette. Changing the
// theme visibly re-colors Background/Surface/accent/danger everywhere.

type UIServer struct {
	themes   *ThemeStore
	pairing  *PairingMode
	isPaired func() bool
	address  func() *string // current LAN ip, nil = no network
	hostname func() string
	dataDir  string
	logPath  string
	quit     func()
	openLog  func() error

	mu sync.Mutex
}

func NewUIServer(themes *ThemeStore, pairing *PairingMode, isPaired func() bool,
	address func() *string, hostname func() string, dataDir, logPath string, quit func()) *UIServer {
	return &UIServer{themes: themes, pairing: pairing, isPaired: isPaired, address: address,
		hostname: hostname, dataDir: dataDir, logPath: logPath, quit: quit,
		openLog: func() error { return openFolder(dataDir) }}
}

func openFolder(dir string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

func (s *UIServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.page)
	mux.HandleFunc("/theme", s.setTheme)
	mux.HandleFunc("/pair/begin", s.beginPairing)
	mux.HandleFunc("/open-log", s.openLogFolder)
	mux.HandleFunc("/quit", s.quitAgent)
	mux.HandleFunc("/api/theme", s.apiTheme)
	return mux
}

type themeOption struct {
	ID      string
	Label   string
	Group   string
	Current bool
	Swatch1 string // HeaderOnEnd
	Swatch2 string // Success
	Swatch3 string // Surface
}

type pageData struct {
	Palette     Palette
	Title       string
	Paired      bool
	PairedText  string
	AddressText string
	Hostname    string
	Code        *string
	CodeDisplay string
	Version     string
	DataDir     string
	LogPath     string
	Options     []themeOption
}

func pairingStatus(paired bool) string {
	if paired {
		return "Paired with phone"
	}
	return "Not paired yet"
}

func networkStatus(addr *string) string {
	if addr == nil {
		return "No network"
	}
	return "Listening on " + *addr
}

func (s *UIServer) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	p := s.themes.Palette()
	var opts []themeOption
	for _, t := range AllThemes() {
		opts = append(opts, themeOption{ID: t.ID, Label: t.Label, Group: t.Group,
			Current: t.ID == p.ID, Swatch1: t.HeaderOnEnd, Swatch2: t.Success, Swatch3: t.Surface})
	}
	var code *string
	codeDisplay := ""
	if c := s.pairing.ActiveCode(); c != nil {
		code = c
		codeDisplay = chunkCode(*c)
	}
	addr := s.address()
	data := pageData{
		Palette: p, Title: "Wake agent", Paired: s.isPaired(),
		PairedText: pairingStatus(s.isPaired()), AddressText: networkStatus(addr),
		Hostname: s.hostname(), Code: code, CodeDisplay: codeDisplay,
		Version: AgentVersion, DataDir: s.dataDir, LogPath: s.logPath, Options: opts,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = statusTemplate.Execute(w, data)
}

func chunkCode(code string) string {
	if len(code) == 6 {
		return code[:3] + " " + code[3:]
	}
	return code
}

func (s *UIServer) setTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.FormValue("themeId")
	if id == "" {
		// JSON body fallback: {"themeId":"ember"}
		var req struct {
			ThemeID string `json:"themeId"`
		}
		_ = jsonDecode(r, &req)
		id = req.ThemeID
	}
	if ValidThemeID(id) {
		s.themes.SetTheme(id)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *UIServer) apiTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		p := s.themes.Palette()
		writeJSON(w, http.StatusOK, map[string]any{"themeId": p.ID, "label": p.Label, "group": p.Group})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ThemeID string `json:"themeId"`
	}
	if err := jsonDecode(r, &req); err != nil || !ValidThemeID(req.ThemeID) {
		writeError(w, nowMs(), http.StatusBadRequest, "bad_request", nil)
		return
	}
	p := s.themes.SetTheme(req.ThemeID)
	writeJSON(w, http.StatusOK, map[string]any{"themeId": p.ID})
}

func (s *UIServer) beginPairing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.pairing.Begin()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *UIServer) openLogFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = s.openLog()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *UIServer) quitAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintln(w, "quitting")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if s.quit != nil {
		go s.quit()
	}
}

func (s *UIServer) setPairedText() string { return pairingStatus(s.isPaired()) }

var statusTemplate = template.Must(template.New("status").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Wake agent</title>
<style>
:root{
  --background:{{.Palette.Background}};
  --surface:{{.Palette.Surface}};
  --outline:{{.Palette.Outline}};
  --on-surface:{{.Palette.OnSurface}};
  --on-surface-muted:{{.Palette.OnSurfaceMuted}};
  --success:{{.Palette.Success}};
  --success-text:{{.Palette.SuccessText}};
  --warning:{{.Palette.Warning}};
  --neutral:{{.Palette.Neutral}};
  --danger:{{.Palette.Danger}};
  --danger-container:{{.Palette.DangerContainer}};
  --danger-outline:{{.Palette.DangerOutline}};
  --header-on-end:{{.Palette.HeaderOnEnd}};
  --ring:{{.Palette.Ring}};
  --snackbar:{{.Palette.Snackbar}};
  --snackbar-text:{{.Palette.SnackbarText}};
  --notice-container:{{.Palette.NoticeContainer}};
  --notice-outline:{{.Palette.NoticeOutline}};
}
body{background:var(--background);color:var(--on-surface);font-family:"Segoe UI",system-ui,sans-serif;margin:0;display:flex;justify-content:center;padding:32px 16px}
.card{background:linear-gradient(176deg,var(--surface),var(--background));border:1px solid var(--outline);border-radius:16px;max-width:560px;width:100%;padding:24px}
h1{font-size:15pt;margin:0 0 4px}
.muted{color:var(--on-surface-muted)}
.dot{display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:8px;background:var(--success)}
.dot.warn{background:var(--warning)}
.row{margin:10px 0}
button{background:var(--surface);color:var(--on-surface);border:1px solid var(--outline);border-radius:10px;padding:8px 14px;cursor:pointer;font:inherit}
button:hover{background:var(--outline)}
.danger{color:var(--danger)}
.code{font-size:56pt;font-weight:bold;text-align:center;margin:16px 0 4px;letter-spacing:2px}
.waiting{text-align:center;color:var(--on-surface-muted);margin-bottom:16px}
.notice{background:var(--notice-container);border:1px solid var(--notice-outline);border-radius:10px;padding:10px 12px;margin:12px 0}
.swatch{display:inline-block;width:14px;height:14px;border-radius:50%;border:1px solid var(--outline);margin-right:4px;vertical-align:middle}
select{background:var(--surface);color:var(--on-surface);border:1px solid var(--outline);border-radius:8px;padding:6px}
hr{border:none;border-top:1px solid var(--outline);margin:16px 0}
form.inline{display:inline}
</style>
</head>
<body>
<main class="card">
  <h1>{{.Title}}</h1>
  <p class="muted">{{.Hostname}} &middot; agent {{.Version}}</p>
  <p class="row"><span class="dot{{if not .Paired}} warn{{end}}"></span>{{.PairedText}}</p>
  <p class="row"><span class="dot{{if eq .AddressText "No network"}} warn{{end}}"></span>{{.AddressText}}</p>
  <hr>
  {{if .Code}}
  <p>Pair phone</p>
  <p>Enter this code on your phone</p>
  <p class="code">{{.CodeDisplay}}</p>
  <p class="waiting">Waiting for phone&hellip;</p>
  {{else}}
  <form method="post" action="/pair/begin">
    <button type="submit">Pair a phone&hellip;</button>
    <span class="muted">Shows a 6-digit code to type in the app</span>
  </form>
  {{end}}
  <hr>
  <form method="post" action="/open-log" class="inline">
    <button type="submit">Open log folder</button>
  </form>
  <span class="muted">{{.LogPath}}</span>
  <hr>
  <p><strong>Theme</strong> <span class="muted">({{$.Palette.Label}} &middot; {{$.Palette.ID}})</span></p>
  <p class="notice">The phone app does not send its theme over the wire protocol (unchanged APK). Pick the matching theme here; it is saved on this PC. A future phone themeId will be accepted automatically.</p>
  <form method="post" action="/theme">
    <select name="themeId" aria-label="Theme">
      {{range .Options}}<option value="{{.ID}}"{{if .Current}} selected{{end}}>{{.Label}} ({{.Group}})</option>{{end}}
    </select>
    <button type="submit">Apply theme</button>
  </form>
  <p>
    {{range .Options}}<span class="swatch" style="background:{{.Swatch2}}" title="{{.Label}}"></span>{{end}}
  </p>
  <hr>
  <form method="post" action="/quit" class="inline">
    <button type="submit" class="danger">Quit Wake agent</button>
  </form>
</main>
</body>
</html>
`))
