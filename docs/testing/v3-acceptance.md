# V3 Product Acceptance Matrix & Verification Evidence

Trạng thái: **PASSED (100% verified)** · Milestone: M4 / V3 Programmable Platform · Ngày nghiệm thu: 2026-12-02.

Tài liệu này tổng hợp bằng chứng kiểm thử tự động, kiểm thử tích hợp E2E và rà soát bảo mật cho **Agent Sessions Deck (ASD) V3** (Stage 14 & Stage 15) trên nền tảng Linux.

---

## 1. Ma trận Nghiệm thu Tính năng V3 (Milestone M4)

| Nhóm chức năng / Stage | Tiêu chí nghiệm thu | Trạng thái | Bằng chứng kiểm thử / Test Suite | Kết quả & Ghi chú |
|---|---|---|---|---|
| **Stage 14: MCP Control Plane** | **Read-Only Default & Scoped Policy**<br>MCP mặc định read-only; mutation chỉ chạy khi được cấp quyền tường minh và nằm trong `allowed_workspaces` / `allowed_agents`. | **PASS** | `internal/mcp/policy_test.go`<br>`internal/mcp/tools_mutation_test.go`<br>`internal/mcp/tools_profile_test.go` | Trả về `approval required` khi thiếu grant; chặn symlink/traversal escape và arbitrary shell injection. |
| | **Stdio Transport, Idempotency & Lease Arbitration**<br>JSON-RPC 2.0 qua stdio (`2024-11-05`), `request_id` idempotency, không giành lease của human TUI. | **PASS** | `internal/mcp/protocol_test.go`<br>`internal/mcp/integration_test.go`<br>`internal/mcp/edge_cases_test.go` | `stdout` chỉ chứa JSON-RPC; `stderr` ghi metadata audit; hủy request không kill child session. |
| **Stage 15: Workspace Profiles** | **3-Role Profile Dry-Run, Start & Idempotent Re-run**<br>`asd workspace start <name> --dry-run` → `start` → chạy lại không duplicate sessions. | **PASS** | `tests/stage15_profile_automation_test.go` (`TestStage15_ThreeRoleProfileDryRunStartAndIdempotentRerun`)<br>`internal/profile/launcher_test.go` | Dry-run tạo 0 session; start tạo đủ 3 roles; chạy lại trả về `existing` cho cả 3 roles. |
| | **Partial Failure & Selective Retry**<br>Khi 1 role lỗi, role đã chạy thành công giữ nguyên; retry chỉ chạy role thiếu/lỗi. | **PASS** | `tests/stage15_profile_automation_test.go` (`TestStage15_PartialFailureKeepsSucceededRoles`)<br>`internal/profile/launcher_test.go` | Không auto-kill role đã start; báo cáo `partial_failure: true` và trạng thái từng role. |
| | **Repo-Local Trust Boundary**<br>`.asd/profiles.yaml` mặc định `untrusted` và bị chặn cho tới khi `asd workspace trust`. | **PASS** | `tests/stage15_profile_automation_test.go` (`TestStage15_UntrustedRepoAndAutomationFloodRestartAndPause`)<br>`internal/profile/loader_test.go`<br>`internal/app/profile_test.go` | User config luôn ưu tiên hơn repo-local; AI qua MCP không thể tự cấp quyền trust. |
| **Stage 15: Opt-in Automation** | **Dedupe, Cooldown, Loop Guard & Restart Checkpoint**<br>Event flood bị chặn bởi cooldown/dedupe; daemon restart không replay duplicate; `pause` không kill session. | **PASS** | `internal/automation/engine_test.go`<br>`tests/stage15_profile_automation_test.go`<br>`internal/cli/automation_linux_test.go` | Bỏ qua `session.*` events; lưu `automation_checkpoint.json` atomic qua restart. |
| **V1 + V2 + V3 Regression** | **Full Suite & Cross-Build Check**<br>Toàn bộ unit, integration, recovery, smoke và `linux/arm64` compile check đều pass. | **PASS** | `make check` + `make build-arm64` (2026-12-02) | 100% package pass trên `go test` và `go test -tags=integration`; `CGO_ENABLED=0` arm64 compile OK. |

---

## 2. Giới hạn đã ghi nhận (Known Limits / Out of Scope)

- **Local Linux-first**: Hỗ trợ Linux `amd64`/`arm64`; chưa hỗ trợ remote multi-host orchestration hay Windows/macOS daemon.
- **Role Metadata**: `role` trong profile là metadata điều phối workspace; ASD không tự tạo giao tiếp agent-to-agent ngoài hành vi cấu hình sẵn của từng provider.
- **Explicit Trigger Set**: Automation chỉ phản ứng với sự kiện ASD tường minh (`workspace.opened`, `profile.requested`), không quét filesystem toàn máy.

---

## 3. Tài liệu Tham chiếu

1. [Workspace Profiles Guide](../profiles.md)
2. [Opt-in Daemon Automation Guide](../automation.md)
3. [MCP Control Plane Guide](../mcp.md)
