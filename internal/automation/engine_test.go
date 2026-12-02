package automation

import (
	"context"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

type fakeStarter struct {
	calls []string
}

func (f *fakeStarter) StartProfile(_ context.Context, name string, _ bool) (profile.StartResult, error) {
	f.calls = append(f.calls, name)
	return profile.StartResult{ProfileName: name}, nil
}

func TestEngineDedupeCooldownLoopGuardAndRestartCheckpoint(t *testing.T) {
	stateDir := t.TempDir()
	store := NewCheckpointStore(stateDir)
	cfg := config.Automation{
		Enabled:       true,
		Cooldown:      "10s",
		MaxConcurrent: 1,
		Rules: []config.AutomationRule{
			{
				ID:      "auto-triad",
				Enabled: true,
				Trigger: string(TriggerWorkspaceOpened),
				Profile: "triad",
				Mode:    "auto_start",
			},
		},
	}

	starter := &fakeStarter{}
	eng, err := NewEngine(cfg, starter, store)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

	// Self-trigger loop guard ignores session.* events.
	if out := eng.HandleEvent(context.Background(), TriggerEvent{
		ID:              "ev-loop",
		Type:            TriggerWorkspaceOpened,
		SourceEventType: "session.started",
		At:              t0,
	}); len(out) != 0 || len(starter.calls) != 0 {
		t.Fatalf("expected session.started to be ignored, got %+v", out)
	}

	// First event launches once.
	out1 := eng.HandleEvent(context.Background(), TriggerEvent{
		ID:       "ev-1",
		Type:     TriggerWorkspaceOpened,
		Revision: 5,
		At:       t0,
	})
	if len(out1) != 1 || out1[0].Status != OutcomeStarted || len(starter.calls) != 1 {
		t.Fatalf("first event outcomes = %+v, calls = %v", out1, starter.calls)
	}

	// Duplicate event ID is deduped.
	outDup := eng.HandleEvent(context.Background(), TriggerEvent{
		ID:       "ev-1",
		Type:     TriggerWorkspaceOpened,
		Revision: 5,
		At:       t0.Add(time.Second),
	})
	if len(outDup) != 1 || outDup[0].Status != OutcomeDeduped || len(starter.calls) != 1 {
		t.Fatalf("duplicate event outcomes = %+v, calls = %v", outDup, starter.calls)
	}

	// New event within cooldown window is skipped with OutcomeCooldown.
	outCool := eng.HandleEvent(context.Background(), TriggerEvent{
		ID:       "ev-2",
		Type:     TriggerWorkspaceOpened,
		Revision: 6,
		At:       t0.Add(3 * time.Second),
	})
	if len(outCool) != 1 || outCool[0].Status != OutcomeCooldown || len(starter.calls) != 1 {
		t.Fatalf("cooldown event outcomes = %+v, calls = %v", outCool, starter.calls)
	}

	// Simulate daemon restart: new Engine loads checkpoint and still dedupes ev-1.
	starter2 := &fakeStarter{}
	eng2, err := NewEngine(cfg, starter2, store)
	if err != nil {
		t.Fatalf("NewEngine restart: %v", err)
	}
	outRestartDup := eng2.HandleEvent(context.Background(), TriggerEvent{
		ID:       "ev-1",
		Type:     TriggerWorkspaceOpened,
		Revision: 5,
		At:       t0.Add(time.Minute),
	})
	if len(outRestartDup) != 1 || outRestartDup[0].Status != OutcomeDeduped || len(starter2.calls) != 0 {
		t.Fatalf("post-restart dedupe outcomes = %+v, calls = %v", outRestartDup, starter2.calls)
	}

	// Pause stops further launches without error.
	if err := eng2.SetPaused(true); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}
	outPaused := eng2.HandleEvent(context.Background(), TriggerEvent{
		ID:       "ev-3",
		Type:     TriggerWorkspaceOpened,
		Revision: 7,
		At:       t0.Add(2 * time.Minute),
	})
	if len(outPaused) != 1 || outPaused[0].Status != OutcomePaused || len(starter2.calls) != 0 {
		t.Fatalf("paused outcomes = %+v, calls = %v", outPaused, starter2.calls)
	}
}
