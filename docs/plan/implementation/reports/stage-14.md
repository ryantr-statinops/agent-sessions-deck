# Stage 14 — V3 MCP Control Plane

Status: **COMPLETE** · Milestone: **M4 / V3 Control Plane** · Dependencies: Stage 11, Stage 12, Stage 13.

## Implemented & Verified

- **Configuration Schema (`internal/config/`)**:
  - Added MCP configuration schema with read-only defaults (`mcp.read_only: true`), explicit mutation tool allowlists, agent allowlists, and canonical workspace allowlists (`allowed_workspaces`).

- **MCP Server, Transport & Protocol (`internal/mcp/`)**:
  - `types.go`, `protocol.go`: Implemented pure Go JSON-RPC 2.0 stdio framing and MCP protocol handshake (`initialize`, `ping`), pinned to protocol version `"2024-11-05"` without external network/TCP listeners.
  - `server.go`, `client.go`: Implemented MCP server adapter acting strictly as an IPC client of `agentd` (no second `SessionManager` or store writer). `stdout` is strictly reserved for JSON-RPC frames; logs and audit entries go to `stderr`.
  - `policy.go`: Implemented security policy engine, canonical workspace containment (symlink and traversal protection), declared agent ID verification (rejecting raw executables/argv/env injection), and typed `approval-required` errors for ungranted mutations.
  - `idempotency.go`, `audit.go`: Implemented mutation request ID deduplication, attempt generation guards, and metadata-only audit logging to `stderr` (no raw prompts, input bytes, or secrets logged).
  - `tools_read.go`: Implemented 8 read-only tools with bounded pagination and stable IDs: `list_agents`, `list_workspaces`, `get_workspace`, `get_process`, `list_sessions`, `get_session`, `find_session`, and `get_recent_events`.
  - `tools_mutation.go`: Implemented 4 controlled mutation tools: `start_session`, `stop_session`, `restart_session` (with generation guards), and `interact_session` (bounded screen read and input write with shared human/AI lease arbitration).

- **CLI Entrypoint (`internal/cli/mcp_linux.go`)**:
  - Added `asd mcp serve` subcommand with stdio transport, daemon IPC connection, and CLI policy flags (`--read-only`, `--allow-mutations`, `--allow-tool`).

- **Documentation (`docs/mcp.md`)**:
  - Published architecture overview, local OS trust model, security & policy model, read-only and mutation tool specifications, and sample AI client configurations (Claude Code / Claude Desktop).

- **Verification & Edge-Case Tests (`internal/mcp/`, `internal/cli/`)**:
  - `protocol_test.go`, `server_test.go`: JSON-RPC 2.0 stdio framing, handshake, and server dispatch tests.
  - `policy_test.go`, `idempotency_test.go`: Policy enforcement, canonical workspace allowlist, and mutation deduplication tests.
  - `tools_read_test.go`, `tools_mutation_test.go`: Unit and contract tests for read-only and mutation tools, policy rejection, and lease conflict (`CodeConflict`).
  - `integration_test.go`, `edge_cases_test.go`: Protocol integration tests with mock and live daemon IPC, malformed JSON-RPC, symlink traversal escape, and request cancellation without killing child sessions.
  - `internal/cli/mcp_linux_test.go`: CLI subcommand wiring and flag validation tests.

## Verification Evidence

1. **Full Suite Verification (`make check` on `7845e87`, 2026-12-02)**:
   - `make fmt-check`: PASSED.
   - `make lint` (`go vet -tags=integration ./...`): PASSED.
   - `make test` (`go test -count=1 -timeout 5m ./...`): PASSED across all packages, including `internal/mcp` (0.120s) and `internal/cli` (6.423s).
   - `make test-integration` (`go test -count=1 -tags=integration -timeout 10m ./...`): PASSED across all packages, including `internal/mcp` (0.124s) and `internal/cli` (5.972s).
   - `make smoke`: PASSED (`bin/asd` and `bin/agentd` version `7845e87` built and verified with `--help` and `--version`).

2. **Checklist & Acceptance Criteria**:
   - [x] Pinned MCP protocol version (`2024-11-05`) over local stdio transport; no network/TCP listener.
   - [x] MCP server acts strictly as `agentd` client without second `SessionManager` or store writer.
   - [x] Read-only tools (`list_agents`, `list_sessions`, `get_session`, `find_session`, `list_workspaces`, `get_workspace`, `get_process`, `get_recent_events`) with bounded pagination.
   - [x] Controlled mutation tools (`start_session`, `stop_session`, `restart_session`, `interact_session`) routed through application service.
   - [x] Default read-only policy; raw executable/argv/env injection rejected.
   - [x] Canonical workspace allowlist with symlink/traversal protection.
   - [x] Mutation `request_id` idempotency and attempt generation guards.
   - [x] Non-blocking typed `approval-required` error when mutation lacks explicit grant.
   - [x] `interact_session` bounded screen read and human/AI lease arbitration.
   - [x] Untrusted terminal output handling (bounded bytes, metadata/content separation).
   - [x] Metadata-only audit logging on `stderr`; `stdout` reserved for JSON-RPC frames.
   - [x] Cancellation/disconnect ends only the request without killing child sessions.
   - [x] Documentation published at `docs/mcp.md`.
