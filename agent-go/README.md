# wake/agent-go — Go desktop agent

A Go rewrite of the Kotlin/JVM desktop agent in `../agent/`, wire-compatible
with the unchanged Android APK in `../app/` and the signed protocol in
`../protocol/`. The Kotlin agent stays in-tree as the legacy reference; this
directory adds the Go implementation beside it. Nothing in `agent/`,
`protocol/`, `app/`, `credential-provider/`, or `pc-setup/` is modified.

Module: `wake/agent-go` (Go 1.27). Dependencies: standard library only, plus
`golang.org/x/sys` (already in the local module cache; used for
`GetAdaptersAddresses`, named-pipe `CreateFile`, DPAPI, and file locking on
Windows). The build works fully offline with `GOPROXY=off`.

## Build and run

```powershell
cd agent-go
$env:GOPROXY = "off"
go build ./...        # or: go build -o wake-agent.exe .
go test ./...
.\wake-agent.exe      # console agent (tray mode in Kotlin)
.\wake-agent.exe --pair
.\wake-agent.exe --signin
```

Modes (one binary, selected by flag):

- default — the tray-agent equivalent: signed HTTP API on the LAN IPv4,
  UDP discovery, and a loopback status web page (see UI below).
- `--pair` — additionally begins pairing at startup and logs
  `pairing code: NNNNNN` (same headless surface as Kotlin `--pair`).
- `--signin` — the pre-login sign-in program: serves port 47615 only while
  the credential-provider pipe exists (5 s grace + in-flight drain, 25 s
  hard cap), logging to `%ProgramData%\Wake\logs\signin.log`.

Never run the Go agent and the Kotlin agent at the same time: they bind the
same ports (47613/47614, and 47615 in sign-in mode). To replace the Kotlin
agent, stop it (tray → Quit Wake agent, or end the packaged process), then
start the Go binary. Installer integration (startup tasks, ACLs, the
credential-provider registration under `pc-setup/` and
`credential-provider/`) is unchanged and still expects the same data
locations; packaging the Go binary as `WakeAgent.exe`/`WakeSignIn.exe` for
jpackage-style installers is future work (see Parity below).

## Environment overrides

All default to the upstream Kotlin values.

| Variable | Default | Meaning |
|---|---|---|
| `WAKE_AGENT_PORT_BASE` | `47613` | HTTP = base, discovery = base+1, sign-in = base+2, loopback UI = base+3 |
| `WAKE_AGENT_UI_PORT` | base+3 | Explicit loopback status-page port |
| `WAKE_AGENT_DATA_DIR` | `%LOCALAPPDATA%\Wake` | `agent.log`, `agent.lock`, `agent-config.json` |
| `WAKE_AGENT_ROAMING_DIR` | `%APPDATA%\Wake` | `secret.bin` (raw 32-byte pairing secret) |
| `WAKE_AGENT_SIGNIN_DIR` | `%ProgramData%\Wake\signin` | `signin.key` (DPAPI machine-scope blob) |
| `WAKE_AGENT_LOG_DIR` | `%ProgramData%\Wake\logs` | Sign-in mode log/lock directory |
| `WAKE_AGENT_THEME` | persisted config, else `dusk` | Initial theme id (see Theme) |

For dev/smoke runs, point the data/roaming dirs at a temp folder and shift
`WAKE_AGENT_PORT_BASE` so nothing collides with a running Kotlin agent —
exactly as the smoke test for this rewrite did (base `57613`, temp dirs;
power actions are never exercised because no signed command was sent).

## Wire parity

Same APK, unchanged. Implemented and test-verified:

- Ports 47613 (agent HTTP, LAN IPv4 bind), 47614 (UDP discovery, wildcard
  bind + same-subnet/IPv4/probe filter), 47615 (sign-in HTTP, LAN IPv4 bind,
  gated by pipe existence), 9 (WoL destination; agent never sends it).
- Magic packet (102 bytes) and MAC parsing — for parity/tests; the agent
  neither sends nor receives WoL packets.
- Signing: HMAC-SHA256 over `METHOD\npath\ntimestampMs\nnonce\nhex(sha256(body))`,
  Base64url-no-pad, headers `X-Wake-Timestamp/Nonce/Signature`; verify order
  not_paired > bad_signature > stale (>30000 ms, with `staleProof`) > replay
  (60 s nonce memory, never burned on bad signature/stale). Golden vectors
  from the protocol spec's computed set are asserted in tests, alongside the
  verbatim Kotlin fixtures (secret `00..1f`, RFC 5869 HKDF case 1).
- Pairing: unsigned `/pair/start` + `/pair/finish`, 6-digit code
  (TTL 120000 ms), single busy session, one parsed finish attempt ends the
  window (`403 bad_code`), X25519 + HKDF transcript derivation, SPKI
  Base64url keys, `confirmTag` per role. Both sides derive the identical
  32-byte secret (golden-tested).
- Signed routes: `GET /status`, `POST /command`, `POST /command/cancel`,
  `POST /unlock` (47613, pairing secret) and `GET /signin/status`,
  `POST /signin/unlock` (47615, sign-in key). Body cap 4096 bytes checked
  before auth (`413 too_large`); exact `(method, path)` routing else
  `404 not_found`; `400 bad_request`, `401` family, `403`, `409` as spec'd.
- Command scheduling: shutdown/reboot delayed 3000 ms, single
  replaceable pending slot with UUID ids, cancel by id, pending exposed in
  `/status`; sleep/lock immediate with null id/firesAt.
- Unlock sealing: HKDF `wake-unlock-v1` AES-256-GCM, random 12-byte IV,
  128-bit tag, AAD = request nonce; sign-in key = HKDF `wake-signin-v1`
  (never the pairing secret itself).
- Discovery: probe `WAKE-DISCOVER-1` (trimmed), unicast `DiscoveryReply`
  JSON, `agentVersion` reported as `1.2` on the wire (Kotlin parity).
- Named-pipe relay to the credential provider is implemented on Windows
  with `golang.org/x/sys/windows` (`\\.\pipe\wake-unlock`, message mode,
  SYSTEM-owner refusal, password/frame zeroing on every path, 15 s reply
  timeout + 1 s settle, NTSTATUS → `UnlockResult` mapping). Off Windows a
  build-tagged stub returns a typed unavailable error — never fake success.

## Agent behavior parity

- Listeners rebuild on LAN IPv4 change (30 s refresh tick); HTTP bound to
  the LAN IPv4 only; discovery wildcard with subnet filter. LAN picking
  mirrors `LanInterface.kt` (gateway-subnet physical first, VPN/tunnel/
  virtual exclusions, Hyper-V only via the gateway subnet, private-IP
  fallback) using `GetAdaptersAddresses` friendly names, and the default
  gateway via the same `route print -4` lowest-metric parse.
- Power actions sit behind a `PowerExecutor` interface. Windows
  implementation: `shutdown /s /f /t 0` and `shutdown /r /f /t 0` as
  fire-and-forget child processes (reaped, never waited on by the
  scheduler), `powrprof.SetSuspendState(0,0,0)`, `user32.LockWorkStation`,
  with the same log lines (`running shutdown /s /f /t 0`,
  `sleep requested, result=<byte>`, `lock requested, result=<bool>`).
  Tests and smoke runs use a fake executor and assert command shapes only —
  real power actions never execute under `go test`.
- Secret store: same location/format as Kotlin — raw 32-byte secret in
  `%APPDATA%\Wake\secret.bin`, cache-once load (defensive copies), `icacls
  /inheritance:r /grant:r <user>:F` after write. No migration needed: the
  Go agent reads a Kotlin-written `secret.bin` (and vice versa) because
  the format is already portable plaintext bytes under ACL.
- Sign-in key store: same layout (`%ProgramData%\Wake\signin\signin.key`),
  DPAPI machine-scope (`CryptProtectData` flags `0x4|0x1`) via
  `golang.org/x/sys/windows`, installer-folder owner-SID trust gate
  (fail-closed), re-read on every load, directory never created. A
  Kotlin-written key unprotects identically on the same machine (DPAPI is
  an OS facility, not a language format), so pairing survives switching
  agents on one PC.
- Single-instance locking (`agent.lock` / `signin.lock` via `LockFileEx`),
  append logging with the same message strings and
  `<LocalDateTime> <msg>` line shape, exit codes (second agent instance
  exits 0; sign-in program exits 1 when its log dir is missing).

Deliberate strengthenings over Kotlin accidentals (wire-safe, UI-only):
one process-wide request verifier, so replay memory survives listener
rebuilds (Kotlin tray reset it per generation; its sign-in program already
shared one verifier), and power-spawn failures are logged instead of
silently killing the timer task.

## UI and theme

The Kotlin agent draws an AWT tray icon plus popup/pairing windows. A
faithful Win32 `NotifyIcon` tray needs a window-procedure message loop; in
pure Go stdlib that is possible but fragile, so this rewrite ships the
sanctioned fallback surface instead: a console agent whose user-visible
surfaces are the log lines (including `pairing code: NNNNNN`) plus a
loopback-only status web page at `http://127.0.0.1:<base+3>/` carrying the
same texts as the tray menu — `Wake agent`, hostname, `Paired with phone` /
`Not paired yet`, `Listening on <ip>` / `No network`, `Pair a phone…`
(+ `Shows a 6-digit code to type in the app`), `Open log folder`,
`Quit Wake agent` — and the same pairing display (`NNN NNN`,
`Waiting for phone…`).

Theme: the phone app's theme is **not** transmitted over the wire protocol
(verified: no theme field exists in any protocol message with the unchanged
APK; per-device themes are a documented non-goal there). The agent
therefore keeps its own local theme choice with the phone's exact ids and
palette hexes, defaulting to `dusk`:

`dusk` (default), `daylight`, `midnight`, `carbon`, `abyss`, `nebula`,
`ember`, `moss` — all 21 stored colors per theme verbatim from
`app/.../ui/theme/Palette.kt`, plus the derived rules (Ring, HeroOnFill,
HeroOnIcon, NoticeContainer/NoticeOutline, Snackbar/SnackbarText) and the
non-color fields. Selecting a theme in the status page (or via
`WAKE_AGENT_THEME`, or an optional `themeId` accepted leniently in agent
config state and in pairing bodies — the documented sync point for a
future phone change) persists to `agent-config.json` and immediately
re-colors the page: every CSS variable (`--background`, `--surface`,
`--success`, `--ring`, `--danger`, …) is rendered from the selected
palette, so the UI visibly flips theme. Unknown ids fall back to `dusk`,
mirroring `themeIdOrDefault`.

## Parity matrix

| Area | Status |
|---|---|
| Wire protocol (signing, pairing, discovery, commands, unlock, sign-in) | Implemented, golden/relational tests pass |
| Command scheduler (3000 ms undo window, replace, cancel) | Implemented |
| Power actions (Windows) via `PowerExecutor` | Implemented; fake-only in tests |
| Secret store (`secret.bin`, same path/format) | Implemented |
| Sign-in key store (DPAPI machine scope, trust gate) | Implemented (Windows); typed unavailable off Windows |
| Named-pipe unlock relay (`\\.\pipe\wake-unlock`) | Implemented (Windows, x/sys); build-tagged typed-error stub off Windows |
| LAN picker + gateway parse | Implemented (`GetAdaptersAddresses` + `route print` parse) |
| Sign-in gate (47615 lifetime) | Implemented |
| Pairing code surfaces | Console log (`--pair`) + status page; no separate window |
| Tray icon/menu/pairing window | Replaced by console + loopback status page (see UI) |
| Theme (8 phone palettes) | Implemented locally (config/UI/env); phone does not transmit themeId today |
| Installer packaging (`WakeAgent.exe`, startup tasks, ACLs) | Legacy-only: unchanged Kotlin/installer assets; Go binary installs by replacement, never alongside |

## Tests

`go test ./...` covers: signing/HKDF/X25519/confirm-tag golden vectors,
magic packet + MAC table, message encode/decode round-trips, verifier
ordering (stale/replay/nonce-burn rules), pairing TTL boundaries,
scheduler undo/replace/immediate semantics against a fake executor,
Windows shutdown command shapes (asserted, never executed), all 8 theme
palettes field-by-field, agent/sign-in HTTP flows over `httptest`
(pairing end-to-end, wrong-code-ends-pairing, 413/404/401 paths, unlock
relay with fake pipe host), pipe frame vectors, relay refusal/zeroing
rules, sign-in gate boundaries, LAN picker cases, gateway parsing, and
both secret stores. Gates run for this rewrite: `gofmt -l .` (clean),
`go vet ./...`, `GOPROXY=off go build ./...`, `GOPROXY=off go test ./...`.
