# CLAUDE.md: scripts

Scoped context for build scripts and Windows machines; the root `CLAUDE.md` rules still apply.

## Environment Notes (Windows)

- `python`, `node`, `npm` available
- `gh` CLI not installed — install with: `winget install --id GitHub.cli`
- `go test ./...` is the canonical test command
- Frontend changes: start the server, validate in browser before marking done
