package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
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

func TestProfilesViewPreviewAndPartialFailureRender(t *testing.T) {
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
	updated, _ := m.handleKeyMsg(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'P'}})
	m2 := updated.(Model)
	if m2.mode != ViewProfiles {
		t.Fatalf("expected ViewProfiles mode, got %v", m2.mode)
	}

	updated2, _ := m2.Update(profileStartResultMsg{
		result: profile.StartResult{
			ProfileName:    "triad",
			WorkspacePath:  wsDir,
			PartialFailure: true,
			Roles: []profile.RoleOutcome{
				{Role: "planner", Agent: agent.ID("claude"), SessionID: "s-1", Status: profile.OutcomeStarted},
				{Role: "coder", Agent: agent.ID("opencode"), Status: profile.OutcomeFailed, Error: "unavailable"},
			},
		},
	})
	m3 := updated2.(Model)
	out := m3.renderProfiles()
	if !strings.Contains(out, "partial_failure=true") || !strings.Contains(out, "[started]") || !strings.Contains(out, "[failed]") {
		t.Fatalf("expected partial failure summary in ViewProfiles:\n%s", out)
	}
}
