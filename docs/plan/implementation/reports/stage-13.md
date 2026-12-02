# Stage 13 — V2 History and Event Persistence

Status: **COMPLETE** · Milestone: **M3 / V2 Acceptance (Gate PASSED)** · Dependencies: Stage 11 (implementation), Stage 12 (V2 gate).

> Note: Stage 13 was implemented and merged into `main` via PR #8 (`d1dca8e`). This report consolidates the implemented scope and verification evidence from [V2 Acceptance Matrix](../../../testing/v2-acceptance.md) and the subsequent full-suite `make check` run on `dev` (`7845e87`).

## Implemented & Verified

- **Storage Architecture Decision (`docs/architecture/adr/0005-history-and-event-persistence.md`)**:
  - Selected an append-only JSONL event journal (`events.jsonl`) and versioned JSON session/attempt records over SQLite to preserve zero-CGO (`CGO_ENABLED=0`) cross-compilation, atomic file replacement semantics, and bounded tail scanning.

- **Config Retention Knobs (`internal/config/`)**:
  - Added configurable retention settings for session attempts and persisted events with documented defaults and explicit prune behavior.

- **Persistent Event Journal & Retention (`internal/store/`)**:
  - `event_journal.go`: Implemented append-only event journal writer with monotonic sequence revision tracking across daemon restarts and bounded cursor queries (`AfterRevision` + limit).
  - `retention.go`: Implemented safe atomic retention pruning (`.events.jsonl.tmp` rename) for both event journal and session attempts with active-record protection (never prunes active sessions or running attempts).
  - `event_journal_bench_test.go`: Added 100k-event query performance and memory benchmark.

- **Application Query & Persistence Hooks (`internal/app/`)**:
  - `history.go`, `events.go`: Defined history/events request-response DTOs, filtering (agent, workspace, time, status), stable pagination, recent events cursor queries, and lifecycle mutation persistence hooks.

- **IPC, CLI & TUI Surfaces (`internal/ipc/`, `internal/cli/`, `internal/tui/`)**:
  - Added IPC framing, RPC dispatch, and client methods for history and events queries.
  - `history_linux.go`, `events_linux.go`: Implemented `asd history` (with filtering and attempt inspection), `asd history prune` (including `--dry-run`), and `asd events` (streaming and querying recent events).
  - Updated TUI session inspector to render past attempt execution timelines (`StartedAt`, `EndedAt`, `Duration`, `ExitCode`, `Reason`) without pretending closed sessions still have a live PTY.

- **Documentation & V2 Acceptance (`docs/history.md`, `docs/testing/v2-acceptance.md`)**:
  - Published the V2 history/events/retention user guide (`docs/history.md`) and the V2 acceptance matrix (`docs/testing/v2-acceptance.md`).

- **Acceptance & Verification Tests (`tests/`, `internal/`)**:
  - `tests/stage13_history_test.go`: Multi-attempt restart and history persistence integration tests.
  - `tests/stage13_events_test.go`: Event journal persistence and subscriber resync integration tests.
  - `internal/store/event_journal_test.go`, `internal/store/retention_test.go`, `internal/app/history_test.go`, `internal/app/events_test.go`, `internal/app/events_query_test.go`, `internal/cli/history_linux_test.go`, `internal/events/event_test.go`, `internal/session/sanitize_test.go`.

## Verification Evidence

1. **V2 Acceptance Matrix (`docs/testing/v2-acceptance.md`, 2026-11-26)**:
   - All V2 M3 criteria (Stage 11, 12, 13) recorded as **PASS** (multi-attempt history, append-only event journal, zero-secrets metadata-only persistence, active-record retention protection, CLI/TUI history surface).
   - 100k-event benchmark (`BenchmarkEventJournalQueryScan`) recorded at **0.57 ms (576 µs)** and **174 KB** RAM on Linux x86_64.

2. **Full Suite Verification (`make check` on `7845e87`, 2026-12-02)**:
   - `make fmt-check`: PASSED.
   - `make lint` (`go vet -tags=integration ./...`): PASSED.
   - `make test` (`go test -count=1 -timeout 5m ./...`): PASSED (`internal/store` 0.809s, `internal/app` 0.132s, `internal/cli` 6.423s, `tests` 5.258s).
   - `make test-integration` (`go test -count=1 -tags=integration -timeout 10m ./...`): PASSED (`internal/store` 0.660s, `tests` 8.334s).
   - `make smoke`: PASSED (`bin/asd` and `bin/agentd` built and verified).

3. **Checklist & Acceptance Criteria**:
   - [x] Storage ADR (`0005`) evaluating JSONL event journal vs SQLite, atomicity, and zero-CGO tradeoffs.
   - [x] Logical session history preserving separate execution attempts across restarts.
   - [x] Transactional/monotonic event ordering and revision persistence across daemon restarts.
   - [x] Metadata-only event payloads; no raw PTY output, prompts, env, or credentials persisted.
   - [x] `asd history` filtering, stable sorting/pagination, and honest past-session TUI inspection.
   - [x] Bounded recent events API with cursor/limit and subscriber resync consistency.
   - [x] Configurable retention with active-record protection and explicit `asd history prune`.
   - [x] Backup/restore guidance, fault resilience, and 100k-event query benchmark.
   - [x] V2 acceptance matrix completed (`docs/testing/v2-acceptance.md`).
