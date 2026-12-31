# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Setup (installs go, goreleaser, golangci-lint, gofumpt, vhs via mise)
mise install
make setup          # go mod tidy

# Test
make test           # go test -v ./... -count=1
go test -v ./app/... -count=1   # single package
make coverage       # generate coverage.txt (excludes uitests)
make coverage-html  # open coverage report in browser

# Lint & Format
make lint           # golangci-lint run
make format         # gofumpt -l -w .

# Build
make build          # goreleaser build --single-target --snapshot --output ./jqcompletion

# Manual UI tests (requires a terminal; sets DEBUGLOG=1)
make testuijsonview
make testuiqueryview
```

Enable debug logging by setting `DEBUGLOG=1`; logs are written to `debug.log`.

## Architecture

This is a [Bubbletea](https://github.com/charmbracelet/bubbletea) TUI app (Elm architecture) with a split-pane layout:

### Packages

- **`main.go`** — Starts `app.Main`. goreleaser writes the version into its variables. It is at the top level so that `go install github.com/matsuren/jqcompletion@latest` works.

- **`app/`** — Top-level bubbletea model
  - `main.go`: CLI arg parsing, optional editor launch (when no file given), bubbletea `Program` setup. On exit, prints the final jq query.
  - `app.go`: Root `model` struct composing `queryview.Model` and `jsonview.Model`. Handles `WindowSizeMsg` (splits width 50/50), `SelectionChangedMsg` (updates JSON output on list nav), `KeyEnter` (evaluates current query), `KeyCtrlT` (switches the output between JSON and key tree), `KeyCtrlS` (saves query to history and opens result read-only in `$EDITOR`).
  - `json.go`: jq query execution via `gojq` (`runQuery`, `RobustQueryJsonData`). `RobustQueryJsonData` falls back to progressively shorter prefix queries, cut at `.` or `|`, if the exact query fails.
  - `completion.go`: `completionEngine` (implements `queryview.Engine` using `sahilm/fuzzy`) suggests paths and builtins for the last stage of a query. `locateCursor` finds that stage and the query that feeds it. `Query` runs on a goroutine and shares the JSON data with the output, so nothing may write to that data.
  - `builtin.go`: The table of jq builtins that completion offers, with the input types they accept and what their argument receives. Add a builtin here.
  - `paths.go`: `listPaths` enumerates all paths in the data, with array lengths as hints.
  - `values.go`: `searchValues` finds values for a query that starts with `/`. Each row is a jq query that selects the array items with the value. `listValues` collects the values once, on the first search.
  - `title.go`: The text above the output (type and size).
  - `tree.go`: `keyTree` draws the keys and types of the output. It uses the same `pathNode` as `listPaths`.
  - `editor.go`: Editor integration using `$EDITOR` (default: vim). Handles temp file creation, file copy/load/save.

- **`queryview/`** — Left panel: text input with debounced fuzzy completion list
  - Defines the `Engine` interface (`Query(context.Context, string) ([]Suggestion, error)`) for pluggable search backends.
  - Debounces typing by 100ms before issuing `queryRequestMsg` → `queryResponseMsg` cycle.
  - Emits `SelectionChangedMsg` when the list selection changes (on nav or new results).

- **`jsonview/`** — Right panel: scrollable viewport rendering pretty-printed JSON below a title line. Only paging keys scroll it, because it receives the same key presses as the query input.

- **`uitests/`** — Standalone manual UI test programs for `jsonview` and `queryview` in isolation (not unit tests; run interactively).

### Data flow

1. User types in `queryview` input → debounced `queryRequestMsg` → `completionEngine.Query()` (fuzzy match over paths and builtins) → list updated.
2. User navigates list → `SelectionChangedMsg` → `app` calls `RobustQueryJsonData` → `jsonview` displays result.
3. User types `|` → `queryview.AcceptRow` replaces the input with the highlighted row, unless `completionEngine.PipeKeepsTyped` says that the typed query already works.
4. User presses Enter → uses raw text input value as jq query. In a value search (`/text`), Enter accepts the highlighted row, because the input is not jq.
5. User presses Ctrl+S → appends current query to history, saves filtered JSON to temp file, opens in `$EDITOR` (read-only for vim/nvim).

## Git

### Git Workflow

- **Never commit directly to main or master**
- For new features: create a branch `feature/<feature-name>` before any code changes
- For bug fixes: create a branch `fix/<bug-name>`

### Committing

- **ONLY commit files YOU changed in THIS session**
- Write clear, conventional commit messages (e.g., `feat: add dark mode toggle`)
- Make small, atomic commits — one logical change per commit
- Run tests before every commit
- NEVER use `git add -A` or `git add .` - these sweep up changes from others
- ALWAYS use `git add <specific-file-paths>` listing only files you modified
- Before committing, run `git status` and verify you are only staging YOUR files
- Track which files you created/modified/deleted during the session

## Core Principles

- **Plan First**: Write plan and create task lists with checkable items
- **Verify Plan**: Check in before starting implementation
- **Simplicity First**: Make every change as simple as possible. Impact minimal code.
- **No Laziness**: Find root causes. No temporary fixes. Senior developer standards.
- **Minimal Impact**: Changes should only touch what's necessary. Avoid introducing bugs.
- **Test coverage**: Add test to cover if you add new features
