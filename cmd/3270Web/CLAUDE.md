# CLAUDE.md: cmd/3270Web

Scoped context for the main package; the root `CLAUDE.md` rules still apply.

## Repository Layout

```
cmd/3270Web/          # Main package: HTTP handlers, routing, chaos, copilot
internal/
  assets/             # Embedded web assets (bindata.go)
  chaos/              # Chaos engine, config, mindmap, persistence, reports
  config/             # XML config loading, s3270 env vars
  copilot/            # GitHub Copilot OAuth + API client + handlers
  host/               # s3270 process lifecycle, screen parsing, status
  render/             # Renderer interface (HTML output abstraction)
  session/            # Session state, workflow replay structures
  sampleapps/         # Local Go-based 3270 test servers
  ...                 # more packages (agent, egress, task, users, ...): `ls internal/` is the full list
web/
  static/             # JS modules, fonts, images, tooltip libs
  templates/          # connect.html, screen.html (main UI), error.html
webapp/WEB-INF/       # Optional 3270Web-config.xml loaded at startup
docs/                 # MkDocs source (chaos-mode, config, rest-api, workflow)
scripts/              # build-windows.ps1, capture-doc-screenshots.mjs
.github/workflows/    # docker-publish.yml, docs-gh-pages.yml
```

## Core Architecture

**App struct** (cmd/3270Web/main.go):
```go
type App struct {
    SessionManager *session.Manager
    Renderer       render.Renderer
    Config         *config.Config
    chaosEngines   *chaosEngineStore
    // ...
}
```

**Request flow:**
```
Browser (web/static/*.js + web/templates/)
  → Gin router (cmd/3270Web/main.go)
  → App handlers (Connect, Screen, Submit, Chaos, Copilot…)
  → internal/session.Manager
  → internal/host.Host (s3270 subprocess)
  → 3270 mainframe host
```

**Key files:**
- `cmd/3270Web/main.go` — routing; handlers are spread across the other files in `cmd/3270Web/`
- `cmd/3270Web/api_v1.go` — REST API (`/api/v1/*`)
- `internal/host/s3270.go` — s3270 binary protocol
- `internal/chaos/engine.go` — chaos exploration logic
- `web/templates/screen.html` — main terminal UI (66 KB)
- `internal/config/config.go` — XML config + env var loading

**Middleware:**
- `SecurityHeadersMiddleware()` — CSP, X-Frame-Options, X-Content-Type-Options
- `OriginRefererCheckMiddleware()` — validates request origin
- CSRF token validation (`csrf.go`)
- Input validation (`validator.go`)

## API

REST endpoints live under `/api/v1/`. See `docs/rest-api.md` for full reference.

## Testing

Tests sit beside the code in every package (`*_test.go`). No Makefile; use `go test` directly:

```bash
go test ./...                      # all packages
go test ./cmd/3270Web/...          # cmd package only
go test ./internal/chaos/...       # chaos package
```

Notable test files: `chaos_test.go` (68 KB), `resiliency_test.go`, `security_test.go`, `workflow_playback_test.go`.

The terminal conformance suite is described in `internal/host/CLAUDE.md`.
