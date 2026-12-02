package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/workspace"
)

func TestDashboardWorkspaceViewShowsProfiles(t *testing.T) {
	wsDir := t.TempDir()
	cfg := config.Default()
	cfg.Profiles = []config.Profile{
		{
			Version: 1,
			Name:    "triad",
			Path:    wsDir,
			Sessions: []config.ProfileSession{
				{Role: "planner", Agent: "claude"},
				{Role: "coder", Agent: "opencode"},
			},
		},
	}

	m := NewModel(Options{Config: cfg})
	m.sessions = []session.SessionSnapshot{
		{
			ID:          "s-1",
			Name:        "triad/planner",
			AgentID:     "claude",
			WorkspaceID: workspace.ID(wsDir),
			Lifecycle:   session.LifecycleRunning,
			ObservedAt:  time.Now(),
		},
	}
	m.reapplyFilter()
	m.SetGroupByWorkspace(true)

	view := m.renderDashboard()
	if !strings.Contains(view, "Profiles: triad (planner, coder)") {
		t.Fatalf("expected profile roles in workspace view, got:\n%s", view)
	}
}
