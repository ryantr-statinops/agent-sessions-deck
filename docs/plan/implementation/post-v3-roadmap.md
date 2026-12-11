# Roadmap hậu V3 — Stage 16+

Trạng thái: `PLANNED` · Phụ thuộc: Stage 00–15 (`DONE`, milestone M0–M4 đã nghiệm thu) · Cỡ việc: từng stage đánh giá lại khi bắt đầu.

## Mục tiêu

Roadmap gốc (Stage 00–15) đã hoàn tất với mốc nghiệm thu V1, V2 và V3. Tài liệu này định nghĩa các hướng mở rộng tiếp theo theo thứ tự ưu tiên giảm dần, để mỗi stage chỉ bắt đầu khi có nhu cầu thực tế và evidence nền tương ứng — không tự động mở rộng phạm vi vì ý tưởng tương lai. Quy tắc giữ nguyên như roadmap gốc: chỉ đánh dấu stage `DONE` khi có report và bằng chứng kiểm thử chạy thật, không chỉ vì đã merge scaffolding.

| Stage | Tên | Phụ thuộc | Đầu ra quan sát được |
|---|---|---|---|
| 16 | Provider compatibility re-verification | 10, 15 | Ma trận provider/terminal thật được làm mới theo phiên bản cụ thể |
| 17 | Security & hardening review | 14, 15 | Báo cáo rà soát bảo mật + fuzz/edge-case cho IPC và MCP |
| 18 | Distribution maturity | 10, 15 | Quy trình phát hành lặp lại được với provenance và kiểm tra nâng cấp |
| 19 | Cross-platform feasibility spike | 11, 17 | Báo cáo spike macOS kèm quyết định go/no-go |
| 20 | UX polish & dogfood backlog | 15 | Backlog sử dụng hằng ngày được phân loại và gắn gate |

## Stage 16 — Provider compatibility re-verification

Trạng thái: `PLANNED` · Cỡ việc: M.

### Mục tiêu

Làm mới bằng chứng tương thích provider thật ngoài fake-agent: các bản Claude Code, Codex CLI và OpenCode cụ thể trên các terminal emulator đã khai báo, để claim hỗ trợ dựa trên version đã kiểm chứng thay vì suy đoán từ CLI đổi flags liên tục.

### Phạm vi và đầu ra

- Bảng ma trận version × terminal (ghi rõ binary version, terminal, ngày kiểm chứng) trong `docs/testing/terminal-compatibility.md` và `docs/providers.md`.
- Smoke launch tương tác thật cho từng provider trong ma trận; provider nào không còn xác minh được thì hạ claim xuống generic provider.
- Ghi lại giới hạn đã biết (TTY yêu cầu, flags đổi, process con tách group) thay vì claim hỗ trợ toàn bộ.

### Acceptance và verification

1. Mỗi provider được claim hỗ trợ có ít nhất một lần launch/interact/stop thành công trên binary thật đúng version ghi trong ma trận.
2. Kiểm thử tự động bằng fake-agent (không cần vendor auth) vẫn pass toàn bộ như trước.
3. Không claim resume conversation của vendor khi chưa có adapter và bằng chứng riêng.

## Stage 17 — Security & hardening review

Trạng thái: `PLANNED` · Phụ thuộc: Stage 14, 15 · Cỡ việc: M–L.

### Mục tiêu

Rà soát độc lập bề mặt tấn công cục bộ đã mở rộng ở V3: MCP policy/allowlist, trust boundary của repo-local profile, automation triggers và IPC framing, trước khi thêm bất kỳ khả năng mutation mới nào.

### Phạm vi và đầu ra

- Báo cáo review bao gồm: canonical workspace containment, mutation grant/approval flow, idempotency key reuse, audit log không chứa secret/prompt, profile trust escalation qua MCP.
- Fuzz và edge-case tests cho JSON-RPC/IPC framing (malformed frame, oversized payload, cancellation giữa mutation) và cho profile loader (symlink, path traversal, manifest giả mạo).
- Bounded output/queue và loop-guard của automation được kiểm chứng bằng tải flood có đo lường.

### Acceptance và verification

1. Mọi phát hiện nghiêm trọng từ review có test hồi quy hoặc ghi nhận giới hạn trong docs trước khi đóng stage.
2. Fuzz/edge-case suite chạy trong `make check` (hoặc target tường minh được tài liệu hóa) và pass.
3. Không thêm mutation tool/capability mới nào trong stage này; chỉ hardening phần đã có.

## Stage 18 — Distribution maturity

Trạng thái: `PLANNED` · Phụ thuộc: Stage 10, 15 · Cỡ việc: M.

### Mục tiêu

Biến quy trình phát hành theo tag (đã có từ V1 và dùng cho v2.0.0/v3.0.0) thành quy trình trưởng thành hơn: provenance rõ ràng, kiểm tra nâng cấp giữa các bản V1→V2→V3 và tài liệu cài đặt luôn khớp artifact thật.

### Phạm vi và đầu ra

- Checklist release lặp lại được từ tag sạch: `make check`, artifacts amd64/arm64, checksums, GitHub Release kèm ghi chú phát hành.
- Kiểm thử nâng cấp dữ liệu state/config giữa các bản phát hành chính (V1 → V2 → V3) trên bộ fixture.
- Rà soát `docs/installation.md` và `docs/migration-v2.md` để mọi lệnh ví dụ trỏ đúng bản mới nhất và đường dẫn release hiện hành.

### Acceptance và verification

1. Phát hành thử một bản từ tag sạch tạo đủ tarball + `sha256sums.txt`, đối chiếu checksum tải về khớp.
2. Fixture state của bản trước nâng cấp lên bản sau mà không mất session/history đã ghi nhận.
3. Không thay đổi hành vi runtime ngoài phạm vi đóng gói/tài liệu trong stage này.

## Stage 19 — Cross-platform feasibility spike

Trạng thái: `PLANNED` · Phụ thuộc: Stage 11, 17 · Cỡ việc: L (spike).

### Mục tiêu

Đánh giá khả thi hỗ trợ macOS (daemon, PTY, process identity, Unix socket) bằng spike có evidence, trước khi bất kỳ cam kết hỗ trợ chính thức nào. Đây là spike kết luận go/no-go, không phải cam kết phát hành Windows/macOS.

### Phạm vi và đầu ra

- Báo cáo spike tại `experiments/` hoặc `docs/architecture/`: phần nào của runtime (`agentd`, PTY, `/proc` metrics, process-group kill) dùng được lại, phần nào cần adapter hệ điều hành.
- Bảng rủi ro theo từng giả định Linux-first (process identity bằng starttime/boot ID, `/proc/[pid]/stat`, tín hiệu và process group).

### Acceptance và verification

1. Báo cáo nêu rõ quyết định go/no-go kèm evidence chạy được/không chạy được trên máy thật hoặc CI phù hợp.
2. Nếu no-go, ghi rõ điều kiện nào thay đổi sẽ mở lại đánh giá; không để code cross-platform nửa vời trong mainline.
3. Spike không làm thay đổi hành vi Linux hiện tại.

## Stage 20 — UX polish & dogfood backlog

Trạng thái: `PLANNED` · Phụ thuộc: Stage 15 · Cỡ việc: S–M theo từng hạng mục.

### Mục tiêu

Thu thập và phân loại backlog từ việc dùng ASD hằng ngày (history/events, profile flow, TUI điều hướng, thông điệp lỗi) rồi chuyển từng hạng mục thành checklist nhỏ có gate riêng, thay vì mở một đợt tính năng lớn chưa có người dùng thật.

### Phạm vi và đầu ra

- Danh sách backlog có nguồn gốc (scenario sử dụng cụ thể), mức ưu tiên và ước lượng S/M/L sơ bộ.
- Mỗi hạng mục được chọn thi công đều có tiêu chí quan sát được và test liên quan trước khi triển khai.

### Acceptance và verification

1. Backlog được ghi nhận thành văn bản với ít nhất một scenario thực tế cho mỗi hạng mục ưu tiên cao.
2. Hạng mục nào hoàn thành đều có report ngắn kèm lệnh kiểm tra đã chạy; hạng mục chưa làm giữ nguyên `PLANNED`, không suy diễn thành đã xong.

## Ngoài phạm vi (chưa cam kết)

- Remote/multi-host orchestration và network listener mặc định.
- Giao tiếp agent-to-agent tự động ngoài hành vi đã cấu hình của từng provider.
- Tự suy luận trạng thái `idle/working` từ độ im lặng của output.
- Hỗ trợ Windows/macOS chính thức trước khi Stage 19 cho quyết định go.

## Phân công và handoff

Mỗi stage bắt đầu bằng việc đọc PRODUCT, file stage này và report của các stage phụ thuộc; xác nhận prerequisite có evidence chứ không chỉ đã merge. Coordinator sở hữu shared contract và quyết định go/no-go ở gate của từng stage; worker chỉ làm đúng phạm vi stage đã chốt.
