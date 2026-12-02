package profile

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/workspace"
)

type fakeLauncher struct {
	calls   []CreateSessionInput
	failFor map[agent.ID]error
	seq     int
}

func (f *fakeLauncher) CreateSession(_ context.Context, in CreateSessionInput) (string, error) {
	f.calls = append(f.calls, in)
	if err := f.failFor[in.Agent]; err != nil {
		return "", err
	}
	f.seq++
	return fmt.Sprintf("sess-%d", f.seq), nil
}

func TestStartTopologyIdempotentAndPartialFailureRetry(t *testing.T) {
	wsDir := t.TempDir()
	prof := Profile{
		Version:       1,
		Name:          "triad",
		Path:          wsDir,
		CanonicalPath: wsDir,
		Source:        SourceUserConfig,
		Trusted:       true,
		Sessions: []RoleSpec{
			{Role: "planner", Agent: "claude"},
			{Role: "coder", Agent: "opencode"},
			{Role: "reviewer", Agent: "codex"},
		},
	}

	available := map[agent.ID]bool{
		"claude":   true,
		"opencode": true,
		"codex":    true,
	}

	// Dry-run makes zero launch calls.
	launcher := &fakeLauncher{}
	dryRes, err := StartTopology(context.Background(), prof, available, nil, launcher, StartOptions{DryRun: true})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if !dryRes.DryRun || len(launcher.calls) != 0 || len(dryRes.Roles) != 3 {
		t.Fatalf("dryRes = %+v, calls = %d", dryRes, len(launcher.calls))
	}

	// Simulate partial failure: codex fails on first attempt.
	launcher = &fakeLauncher{failFor: map[agent.ID]error{"codex": fmt.Errorf("binary timeout")}}
	res1, err := StartTopology(context.Background(), prof, available, nil, launcher, StartOptions{})
	if err != nil {
		t.Fatalf("StartTopology partial: %v", err)
	}
	if !res1.PartialFailure {
		t.Fatalf("expected PartialFailure=true")
	}
	if res1.Roles[0].Status != OutcomeStarted || res1.Roles[1].Status != OutcomeStarted || res1.Roles[2].Status != OutcomeFailed {
		t.Fatalf("unexpected outcomes on partial failure: %+v", res1.Roles)
	}

	// Retry with active snapshots for planner & coder: only reviewer should launch.
	existing := []session.SessionSnapshot{
		{
			ID:          session.ID(res1.Roles[0].SessionID),
			Name:        "triad/planner",
			AgentID:     "claude",
			WorkspaceID: workspace.ID(wsDir),
			Lifecycle:   session.LifecycleRunning,
			ObservedAt:  time.Now(),
		},
		{
			ID:          session.ID(res1.Roles[1].SessionID),
			Name:        "triad/coder",
			AgentID:     "opencode",
			WorkspaceID: workspace.ID(wsDir),
			Lifecycle:   session.LifecycleRunning,
			ObservedAt:  time.Now(),
		},
	}

	launcher.calls = nil
	launcher.failFor = nil
	res2, err := StartTopology(context.Background(), prof, available, existing, launcher, StartOptions{})
	if err != nil {
		t.Fatalf("StartTopology retry: %v", err)
	}
	if res2.PartialFailure {
		t.Fatalf("expected PartialFailure=false on retry")
	}
	if len(launcher.calls) != 1 || launcher.calls[0].Agent != "codex" {
		t.Fatalf("expected only codex to be launched on retry, got %+v", launcher.calls)
	}
	if res2.Roles[0].Status != OutcomeExisting || res2.Roles[1].Status != OutcomeExisting || res2.Roles[2].Status != OutcomeStarted {
		t.Fatalf("unexpected retry outcomes: %+v", res2.Roles)
	}
}

func TestStartTopologyRefusesUntrusted(t *testing.T) {
	wsDir := t.TempDir()
	prof := Profile{
		Version:       1,
		Name:          "untrusted-repo",
		Path:          wsDir,
		CanonicalPath: wsDir,
		Source:        SourceRepoLocal,
		Trusted:       false,
		Sessions:      []RoleSpec{{Role: "coder", Agent: "opencode"}},
	}
	launcher := &fakeLauncher{}
	_, err := StartTopology(context.Background(), prof, map[agent.ID]bool{"opencode": true}, nil, launcher, StartOptions{})
	if err == nil {
		t.Fatalf("expected error launching untrusted profile")
	}
	if len(launcher.calls) != 0 {
		t.Fatalf("expected zero launch calls for untrusted profile")
	}
}
