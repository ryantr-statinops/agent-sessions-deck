//go:build linux

package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/automation"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/daemon"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/ipc"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

func newStage15TestEnv(t *testing.T) (config.Paths, config.Config, string) {
	t.Helper()
	root, err := os.MkdirTemp("", "asd-s15-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	wsDir := filepath.Join(root, "ws")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	paths := config.Paths{
		ConfigDir:  filepath.Join(root, "config"),
		StateDir:   filepath.Join(root, "state"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	cfg := config.Default()
	cfg.Agents = []config.Agent{
		{
			ID:         "fakeagent",
			Name:       "Fake Agent",
			Executable: "/bin/sh",
			Args:       []string{"-c", "while true; do sleep 1; done"},
		},
	}
	cfg.Workspaces = []config.Workspace{{Path: wsDir}}
	return paths, cfg, wsDir
}

func TestStage15_ThreeRoleProfileDryRunStartAndIdempotentRerun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	paths, cfg, wsDir := newStage15TestEnv(t)
	cfg.Profiles = []config.Profile{
		{
			Version: 1,
			Name:    "triad",
			Path:    wsDir,
			Sessions: []config.ProfileSession{
				{Role: "planner", Agent: "fakeagent"},
				{Role: "coder", Agent: "fakeagent"},
				{Role: "reviewer", Agent: "fakeagent"},
			},
		},
	}

	d, err := daemon.New(ctx, paths, cfg)
	if err != nil {
		t.Fatalf("daemon.New: %v", err)
	}
	defer func() {
		_, _ = d.Shutdown(context.Background(), 2*time.Second)
	}()
	go func() { _ = d.Serve(ctx) }()

	sock, err := ipc.SocketPath(paths)
	if err != nil {
		t.Fatal(err)
	}
	client := ipc.NewClient(sock)

	// 1. Dry-run launches zero sessions.
	dry, err := client.StartProfile(ctx, app.StartProfileRequest{Name: "triad", DryRun: true})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if !dry.Result.DryRun || len(dry.Result.Roles) != 3 {
		t.Fatalf("unexpected dry-run result: %+v", dry.Result)
	}
	listBefore, err := client.List(ctx, app.ListRequest{})
	if err != nil || len(listBefore.Snapshot.Sessions) != 0 {
		t.Fatalf("expected 0 sessions after dry-run, got %d (err=%v)", len(listBefore.Snapshot.Sessions), err)
	}

	// 2. Start launches 3 sessions.
	startRes, err := client.StartProfile(ctx, app.StartProfileRequest{Name: "triad"})
	if err != nil {
		t.Fatalf("StartProfile: %v", err)
	}
	if startRes.Result.PartialFailure || len(startRes.Result.Roles) != 3 {
		t.Fatalf("unexpected start result: %+v", startRes.Result)
	}
	for _, r := range startRes.Result.Roles {
		if r.Status != profile.OutcomeStarted || r.SessionID == "" {
			t.Fatalf("expected started role with session ID, got %+v", r)
		}
	}

	// 3. Re-running start does not duplicate sessions.
	rerunRes, err := client.StartProfile(ctx, app.StartProfileRequest{Name: "triad"})
	if err != nil {
		t.Fatalf("StartProfile rerun: %v", err)
	}
	for _, r := range rerunRes.Result.Roles {
		if r.Status != profile.OutcomeExisting {
			t.Fatalf("expected existing on rerun, got %+v", r)
		}
	}
	listAfter, err := client.List(ctx, app.ListRequest{})
	if err != nil || len(listAfter.Snapshot.Sessions) != 3 {
		t.Fatalf("expected 3 total sessions after rerun, got %d (err=%v)", len(listAfter.Snapshot.Sessions), err)
	}
}

func TestStage15_PartialFailureKeepsSucceededRoles(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	paths, cfg, wsDir := newStage15TestEnv(t)
	cfg.Profiles = []config.Profile{
		{
			Version: 1,
			Name:    "partial",
			Path:    wsDir,
			Sessions: []config.ProfileSession{
				{Role: "coder", Agent: "fakeagent"},
				{Role: "missing", Agent: "custom-missing-agent"},
			},
		},
	}

	d, err := daemon.New(ctx, paths, cfg)
	if err != nil {
		t.Fatalf("daemon.New: %v", err)
	}
	defer func() {
		_, _ = d.Shutdown(context.Background(), 2*time.Second)
	}()
	go func() { _ = d.Serve(ctx) }()

	sock, _ := ipc.SocketPath(paths)
	client := ipc.NewClient(sock)

	res, err := client.StartProfile(ctx, app.StartProfileRequest{Name: "partial"})
	if err != nil {
		t.Fatalf("StartProfile: %v", err)
	}
	if !res.Result.PartialFailure {
		t.Fatalf("expected PartialFailure=true")
	}
	if res.Result.Roles[0].Status != profile.OutcomeStarted || res.Result.Roles[1].Status != profile.OutcomeFailed {
		t.Fatalf("unexpected partial outcomes: %+v", res.Result.Roles)
	}

	// Succeeded role remains running.
	list, err := client.List(ctx, app.ListRequest{})
	if err != nil || len(list.Snapshot.Sessions) != 1 {
		t.Fatalf("expected 1 surviving session, got %d (err=%v)", len(list.Snapshot.Sessions), err)
	}
}

func TestStage15_UntrustedRepoAndAutomationFloodRestartAndPause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	paths, cfg, wsDir := newStage15TestEnv(t)
	if err := os.MkdirAll(filepath.Join(wsDir, ".asd"), 0o755); err != nil {
		t.Fatal(err)
	}
	repoYAML := []byte("profiles:\n  - version: 1\n    name: repo-auto\n    sessions:\n      - role: coder\n        agent: fakeagent\n")
	if err := os.WriteFile(filepath.Join(wsDir, profile.RepoProfileRelPath), repoYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg.Automation = config.Automation{
		Enabled:       true,
		Cooldown:      "1h",
		MaxConcurrent: 1,
		Rules: []config.AutomationRule{
			{
				ID:      "r-open",
				Enabled: true,
				Trigger: string(automation.TriggerWorkspaceOpened),
				Profile: "repo-auto",
				Mode:    "auto_start",
			},
		},
	}

	d1, err := daemon.New(ctx, paths, cfg)
	if err != nil {
		t.Fatalf("daemon.New #1: %v", err)
	}
	d1Ctx, d1Cancel := context.WithCancel(ctx)
	go func() { _ = d1.Serve(d1Ctx) }()

	sock, _ := ipc.SocketPath(paths)
	client := ipc.NewClient(sock)

	// 1. Untrusted repo-local profile is blocked even if automation triggers.
	trigUntrusted, err := client.TriggerAutomation(ctx, app.AutomationTriggerRequest{
		Event: automation.TriggerEvent{
			ID:            "ev-untrusted",
			Type:          automation.TriggerWorkspaceOpened,
			WorkspacePath: wsDir,
		},
	})
	if err != nil {
		t.Fatalf("TriggerAutomation untrusted: %v", err)
	}
	if len(trigUntrusted.Outcomes) != 1 || trigUntrusted.Outcomes[0].Status != automation.OutcomeBlocked {
		t.Fatalf("expected OutcomeBlocked for untrusted repo profile, got %+v", trigUntrusted.Outcomes)
	}

	// 2. Trust explicitly, then flood 5 events: only 1 launch occurs (cooldown + dedupe).
	if _, err := client.TrustProfile(ctx, app.TrustProfileRequest{WorkspacePath: wsDir}); err != nil {
		t.Fatalf("TrustProfile: %v", err)
	}
	for i := 0; i < 5; i++ {
		_, err := client.TriggerAutomation(ctx, app.AutomationTriggerRequest{
			Event: automation.TriggerEvent{
				ID:            "ev-flood-" + string(rune('a'+i)),
				Type:          automation.TriggerWorkspaceOpened,
				WorkspacePath: wsDir,
			},
		})
		if err != nil {
			t.Fatalf("TriggerAutomation flood %d: %v", i, err)
		}
	}
	list1, err := client.List(ctx, app.ListRequest{})
	if err != nil || len(list1.Snapshot.Sessions) != 1 {
		t.Fatalf("expected 1 session from flood, got %d (err=%v)", len(list1.Snapshot.Sessions), err)
	}

	// 3. Pause automation does NOT kill the running session.
	stPaused, err := client.AutomationPause(ctx, app.AutomationPauseRequest{Paused: true})
	if err != nil || !stPaused.Paused {
		t.Fatalf("AutomationPause: %+v, err=%v", stPaused, err)
	}
	listAfterPause, err := client.List(ctx, app.ListRequest{})
	if err != nil || len(listAfterPause.Snapshot.Sessions) != 1 || !listAfterPause.Snapshot.Sessions[0].Lifecycle.Active() {
		t.Fatalf("expected running session to survive automation pause: %+v", listAfterPause.Snapshot.Sessions)
	}

	// 4. Restart daemon: checkpoint preserves paused state and processed event IDs.
	d1Cancel()
	_, _ = d1.Shutdown(context.Background(), 2*time.Second)

	d2, err := daemon.New(ctx, paths, cfg)
	if err != nil {
		t.Fatalf("daemon.New #2: %v", err)
	}
	defer func() {
		_, _ = d2.Shutdown(context.Background(), 2*time.Second)
	}()
	go func() { _ = d2.Serve(ctx) }()

	client2 := ipc.NewClient(sock)
	st2, err := client2.AutomationStatus(ctx)
	if err != nil || !st2.Paused || st2.ProcessedCount < 1 {
		t.Fatalf("expected persisted paused & processed checkpoint after restart, got %+v (err=%v)", st2, err)
	}
}
