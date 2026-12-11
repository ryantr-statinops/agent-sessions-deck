# Changelog

All notable changes to the Agent Sessions Deck (`asd`) project will be documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [3.0.0] - 2026-12-02

### Added
- **V3 MCP Control Plane (Stage 14)**:
  - `asd mcp serve` exposing ASD over MCP stdio transport (JSON-RPC 2.0, protocol `2024-11-05`) with no network listener; the MCP server acts strictly as an `agentd` IPC client.
  - 8 read-only tools with bounded pagination: `list_agents`, `list_workspaces`, `get_workspace`, `get_process`, `list_sessions`, `get_session`, `find_session`, `get_recent_events`.
  - 4 controlled mutation tools: `start_session`, `stop_session`, `restart_session` (attempt generation guards), and `interact_session` (bounded screen read/input write with shared human/AI lease arbitration).
  - Security policy engine: read-only by default, explicit mutation allowlists, canonical workspace allowlist with symlink/traversal protection, rejection of raw executable/argv/env injection.
  - Mutation `request_id` idempotency, metadata-only audit logging on `stderr` (`stdout` reserved for JSON-RPC frames); cancellation ends only the request, never child sessions.
- **Workspace Profiles (Stage 15)**:
  - Versioned profile schema (`asd workspace profiles`, `asd workspace start <name> [--dry-run]`), trust boundary for repo-local `.asd/profiles.yaml` (`asd workspace trust`), and user-config profiles trusted by default.
  - Idempotent per-role topology launcher: reports `started`/`existing`/`failed`/`skipped` per role, preserves succeeded roles on partial failure, supports selective retry.
  - TUI workspace profile roles with preview (`d`) and start actions and partial-failure summary.
- **Opt-in Automation (Stage 15)**:
  - Daemon-only automation engine (`asd automation status|pause|resume|trigger`) with event-ID dedupe, per-rule cooldowns, concurrency caps, self-trigger loop guard, and atomic restart checkpoint.
  - Scoped MCP profile tools: read-only `list_profiles`/`preview_profile` and policy-gated, idempotent `start_profile` that cannot grant trust to untrusted repo-local profiles.

### Boundaries and Limitations (V3)
- **Linux-first**: supported on Linux amd64/arm64; no remote multi-host orchestration and no Windows/macOS daemon.
- **Explicit trigger set**: automation reacts only to explicit ASD events (`workspace.opened`, `profile.requested`); it does not scan the filesystem.
- **Role metadata**: a profile `role` is workspace coordination metadata; ASD does not create agent-to-agent communication beyond configured provider behavior.

## [2.0.0] - 2026-11-26

### Added
- **V2 Daemon & Client Migration (Stage 11)**:
  - Background supervisor `agentd` owns sessions, PTYs, and the store; sessions survive TUI/client disconnect while the daemon lives.
  - Daemon lifecycle commands (`run`, `start`, `stop`, `status`) with mutual-exclusion bootstrap, single-writer protection against the V1 foreground owner, and active-session stop protection without `--force`.
- **Workspaces & Observability (Stage 12)**:
  - `asd workspace list` grouping sessions by canonical workspace with Git branch/dirty metadata and probe throttling cache.
  - Process-tree metrics (CPU ticks, RSS bytes, descendant count) with PID-reuse defense, shown in `asd inspect` and the TUI inspector; workspace-grouped dashboard view (`w` toggle).
- **History & Event Persistence (Stage 13)**:
  - `asd history` / `asd events` commands with filtering, attempt inspection, and retention pruning (`asd history prune`) that never deletes active records.
  - Append-only `events.jsonl` journal with monotonic revisions and cursor queries; per-attempt execution history preserved across restarts.
  - Zero-secrets persistence guarantee: metadata only, no raw PTY output, prompts, or credentials stored.

### Boundaries and Limitations (V2)
- **Daemon liveness**: PTY sessions survive client close only while `agentd` remains running; a daemon crash can still lose live PTYs (metadata and liveness are reconciled on restart).
- **Linux/process-tree scope**: metrics cover the managed process tree under `/proc`; processes that escape the process group are not claimed as fully managed.

## [1.0.0] - 2026-11-22

### Added
- **Interactive Terminal View (`ViewTerminal`)**:
  - Full ANSI terminal emulation embedded directly into Bubble Tea TUI.
  - Interactive PTY streaming with zero external process suspension loops.
  - Prefix command state machine via `Ctrl+]`: `s` (detach to deck), `n` (launcher), `[` (scrollback browse), `?` (help), double `Ctrl+]` (literal byte `0x1D`).
  - Bounded 10,000-line scrollback ring buffer with alternate screen bypass.
  - Comprehensive key encoding: F1-F12, Alt/Meta modifiers, arrow keys, Home/End, multibyte UTF-8, and bracketed paste.
  - Host terminal raw-mode restore and panic recovery hooks.
- **Agent Discovery & Provider Support**:
  - Out-of-the-box discovery for `claude`, `codex`, and `opencode` with strict `--version` identity marker verification.
  - Defense against lookalike system utilities (e.g., `omp` media player, `orca` screen reader).
  - Flexible `generic` provider adapter for running custom coding agents and shell scripts.
- **Robust Recovery & Lifecycle Hardening**:
  - Startup reconciliation pass that freezes untracked surviving processes as `SESSION_IO_FAILED` to prevent PID reuse vulnerabilities.
  - Owner instance fencing token and safe automated cleanup of stale Unix sockets.
  - Structured OS signal traps (`SIGTERM`, `SIGHUP`) and bounded graceful termination with 5-second drain window.
  - Per-session mutation serialization ensuring monotonically increasing event revisions.
  - Bounded subscriber event buffer with drop-oldest policy and synthetic `resync` notifications.
  - Automatic secret redaction (`[REDACTED]`) in JSON diagnostic envelopes and TUI banners.
- **V1 CLI & Scriptable Contract**:
  - 10 core commands: `asd` (root/dashboard), `scan`, `list`, `new`, `open`, `inspect`, `rename`, `restart`, `stop`, `kill`.
  - Machine-readable `--json` envelopes for all query and mutation commands.
  - Safety confirmations `--force` and `--yes` for non-interactive destructive operations.
- **Packaging & Release**:
  - Automated release packaging script for `linux/amd64` and `linux/arm64`.
  - Checksum generation (`sha256sums.txt`) and GitHub Actions release workflow.

### Boundaries and Limitations (V1)
- **Single Foreground Owner**: ASD operates as a foreground owner process; when the owner terminates, child sessions are shut down gracefully. Background daemonization is scheduled for V2.
- **Process Restart vs Native Resume**: `restart` executes a new attempt in the session workspace; vendor-specific chat history continuation is not guessed.
- **Zero Vendor Credentials**: ASD does not store, request, or manage vendor API keys or tokens; authentication remains entirely inside the agent CLI's PTY.
