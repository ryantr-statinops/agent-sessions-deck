# Stage 15 — V3 Workspace Profiles and Opt-in Automation

Status: **COMPLETE** · Milestone: **M4 / V3 Acceptance (Gate PASSED)** · Dependencies: Stage 12, Stage 13, Stage 14.

## Implemented & Verified

- **Configuration Schema (`internal/config/`)**:
  - Added `profiles` (version, name, path, sessions with `role`, `agent`, `name`, `args`) and `automation` (`enabled: false` default, `cooldown`, `max_concurrent`, `trusted_repo_profiles`, `rules` for `workspace.opened` and `profile.requested` with `suggest`/`auto_start` modes).

- **Workspace Profiles & Trust Boundary (`internal/profile/`)**:
  - `types.go`, `loader.go`: Implemented profile resolution from user config (trusted) and explicit repo-local `.asd/profiles.yaml` (untrusted by default until persisted via `TrustStore` or `trusted_repo_profiles`), canonical path resolution, and preflight validation (`LaunchPlan`).
  - `launcher.go`: Implemented idempotent `StartTopology` launcher reusing active role sessions (`existing`), reporting per-role outcomes (`started`/`existing`/`failed`/`skipped`), preserving succeeded roles on partial failure, and supporting selective retry.

- **Application, IPC & CLI (`internal/app/`, `internal/ipc/`, `internal/cli/`)**:
  - `internal/app/profile.go`, `internal/app/automation.go`: Added `ProfileClient` (`Profiles`, `StartProfile`, `TrustProfile`) and `AutomationClient` (`AutomationStatus`, `AutomationPause`, `TriggerAutomation`) use cases.
  - `internal/ipc/{frame,dispatcher,client}_linux.go`: Added `OpProfiles`, `OpProfileStart`, `OpProfileTrust`, `OpAutomationStatus`, `OpAutomationPause`, and `OpAutomationTrigger`.
  - `internal/cli/workspace_linux.go`: Added `asd workspace profiles`, `asd workspace start <name> [--dry-run] [--json]`, and `asd workspace trust [path]`.
  - `internal/cli/automation_linux.go`: Added `asd automation status|pause|resume|trigger`.

- **TUI Profile Flows (`internal/tui/`)**:
  - `dashboard.go`: Displayed workspace profile roles under workspace group headers.
  - `profiles.go`: Added `ViewProfiles` (`P` shortcut) with `dry-run` preview (`d`), profile start (`Enter`/`s`), and partial-failure outcome summary.

- **Daemon-Only Opt-in Automation (`internal/automation/`, `internal/daemon/`)**:
  - `engine.go`, `checkpoint.go`: Implemented event-ID deduplication, per-rule cooldowns, concurrency caps, self-trigger loop guard (ignoring `session.*` events), bounded outcome history, and atomic `automation_checkpoint.json` persistence across daemon restarts.
  - `internal/daemon/daemon_linux.go`: Hosted the automation engine exclusively inside `agentd`.

- **MCP Profile Tools (`internal/mcp/tools_profile.go`)**:
  - Added read-only `list_profiles`, `preview_profile` and policy-gated `start_profile` (enforcing `read_only`, `allowed_workspaces`, `allowed_agents`, `request_id` idempotency, and blocking untrusted repo-local profiles).

- **Documentation & Acceptance (`docs/`, `tests/`)**:
  - Published `docs/profiles.md`, `docs/automation.md`, updated `docs/mcp.md`, and recorded V3 acceptance in `docs/testing/v3-acceptance.md`.
  - Added `tests/stage15_profile_automation_test.go` plus unit tests across `internal/config`, `internal/profile`, `internal/app`, `internal/tui`, `internal/automation`, `internal/cli`, and `internal/mcp`.

## Verification Evidence

1. **Full Suite & Cross-Build (`make check && make build-arm64`, 2026-12-02)**:
   - `make fmt-check`: PASSED.
   - `make lint` (`go vet -tags=integration ./...`): PASSED.
   - `make test` (`go test -count=1 -timeout 5m ./...`): PASSED (all packages, including `internal/profile`, `internal/automation`, `internal/app`, `internal/cli`, `internal/tui`, `internal/mcp`, `tests`, `tests/recovery`).
   - `make test-integration` (`go test -count=1 -tags=integration -timeout 10m ./...`): PASSED (all packages).
   - `make smoke`: PASSED (`bin/asd` and `bin/agentd` built and verified).
   - `make build-arm64` (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...`): PASSED.

2. **Checklist & Acceptance Criteria**:
   - [x] Versioned profile schema with stable role IDs, configured agent IDs, and optional literal args.
   - [x] User config trusted by default; repo-local profiles untrusted until explicit trust/import; no auto-run on directory open.
   - [x] Preflight validation and `asd workspace start --dry-run`.
   - [x] Idempotent per-role topology launch without duplicating active sessions.
   - [x] Per-role partial-failure reporting without killing succeeded roles; selective retry.
   - [x] TUI workspace profile role summary, preview, and start actions.
   - [x] Daemon-only opt-in automation with explicit small trigger set, dedupe, cooldown, concurrency cap, loop guard, and restart checkpoint.
   - [x] Immediate pause/resume without killing running sessions; bounded audit outcomes.
   - [x] Scoped MCP profile tools (`list_profiles`, `preview_profile`, `start_profile`) without AI trust-grant escalation.
   - [x] End-to-end V3 regression, documentation, and acceptance report (`docs/testing/v3-acceptance.md`).
