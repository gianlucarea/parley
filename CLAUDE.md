# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Parley is a git-friendly TUI HTTP client written in Go (Bubbletea). Collections are plain TOML files, one per collection; requests use `{{VAR}}` placeholders resolved from `.parley*.env` files.

## Commands

```sh
go build -o parley ./cmd/parley      # build (binary is gitignored at repo root as /parley)
./parley [--env name] [dir]          # run against a directory of .toml collections
go test ./...                        # all tests
go test ./internal/env -run TestName # single test
gofmt -l $(git ls-files '*.go')      # CI fails if this prints anything
go vet ./...
```

CI (`.github/workflows/ci.yml`) runs gofmt check, `go vet`, and `go test`. Releases use goreleaser (`.goreleaser.yaml`).

## Architecture

`cmd/parley/main.go` wires four packages: parse collections -> discover envs -> validate `--env` -> launch the TUI.

- `internal/collection` — `ParseDir`/file parser producing `Collection{Name, FilePath, Requests}`. Collection name comes from the filename. `Request` has `Auth` (`bearer`/`basic`) and an `Expect` block (`status`, `body_contains`) for assertions.
- `internal/env` — `Discover(dir)` builds a `Set` from `.parley.env` plus `.parley.<name>.env` files; `Set.Resolve(name)` merges them; `Substitute` replaces `{{VAR}}`. Precedence: shell env > `.parley.<name>.env` > `.parley.env`.
- `internal/http` — `Execute(req, vars)` substitutes variables into URL/headers/body/auth, applies auth, sends the request, and runs `Expect` assertions against the response (`runAssertions`).
- `internal/tui` — Bubbletea model in `app.go` composing three panes (`sidebar.go`, `editor.go`, `viewer.go`); `e` cycles environments, `Enter` in the editor runs the request.

Env files (`.parley.env`, `.parley.*.env`) are gitignored secrets; `.parley.env.example` is the template. Sample collections live at the repo root (`demo.toml`, `demo2.toml`, `auth-collection.toml`).

## Gotchas

- The README says `.parley.env` is read from the collection directory passed on the command line, but `main.go` currently calls `env.Discover(".")` (the working directory). Check which is intended before changing env loading.
- Stray built binaries (`parlay`, `parley`) may sit in the repo root; don't commit them.
