package profile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/workspace"
)

func TestLoadAllTrustBoundaryAndPrecedence(t *testing.T) {
	tmp := t.TempDir()
	wsUser := filepath.Join(tmp, "ws-user")
	wsRepo := filepath.Join(tmp, "ws-repo")
	stateDir := filepath.Join(tmp, "state")
	for _, d := range []string{wsUser, wsRepo, filepath.Join(wsRepo, ".asd")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	repoYAML := []byte(`
profiles:
  - version: 1
    name: repo-dev
    sessions:
      - role: planner
        agent: claude
  - version: 1
    name: user-dev
    sessions:
      - role: override
        agent: codex
`)
	if err := os.WriteFile(filepath.Join(wsRepo, RepoProfileRelPath), repoYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Profiles = []config.Profile{
		{
			Version: 1,
			Name:    "user-dev",
			Path:    wsUser,
			Sessions: []config.ProfileSession{
				{Role: "coder", Agent: "opencode"},
			},
		},
	}

	ts := NewTrustStore(stateDir)
	profiles, err := LoadAll(cfg, []string{wsRepo}, ts)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("expected 2 profiles (user overrides repo), got %d", len(profiles))
	}

	var repoProf, userProf Profile
	for _, p := range profiles {
		switch p.Name {
		case "repo-dev":
			repoProf = p
		case "user-dev":
			userProf = p
		}
	}
	if !userProf.Trusted || userProf.Source != SourceUserConfig {
		t.Fatalf("user-dev should be trusted user_config: %+v", userProf)
	}
	if repoProf.Trusted || repoProf.Source != SourceRepoLocal {
		t.Fatalf("repo-dev must start untrusted repo_local: %+v", repoProf)
	}

	// Explicit trust via TrustStore flips Trusted to true.
	if _, err := ts.Trust(wsRepo); err != nil {
		t.Fatalf("Trust: %v", err)
	}
	profiles, err = LoadAll(cfg, []string{wsRepo}, ts)
	if err != nil {
		t.Fatalf("LoadAll after trust: %v", err)
	}
	for _, p := range profiles {
		if p.Name == "repo-dev" && !p.Trusted {
			t.Fatalf("repo-dev should be trusted after Trust()")
		}
	}
}

func TestValidatePreflightDryRun(t *testing.T) {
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
		"codex":    false,
	}
	existing := []session.SessionSnapshot{
		{
			ID:          "sess-1",
			Name:        "triad/planner",
			AgentID:     "claude",
			WorkspaceID: workspace.ID(wsDir),
			Lifecycle:   session.LifecycleRunning,
			ObservedAt:  time.Now(),
		},
	}

	plan := ValidatePreflight(prof, available, existing)
	if plan.Valid {
		t.Fatalf("expected plan.Valid=false when reviewer agent is unavailable")
	}
	if len(plan.Roles) != 3 {
		t.Fatalf("roles = %d, want 3", len(plan.Roles))
	}
	if plan.Roles[0].Status != PlanExisting || plan.Roles[0].ExistingSessionID != "sess-1" {
		t.Fatalf("planner role = %+v, want PlanExisting sess-1", plan.Roles[0])
	}
	if plan.Roles[1].Status != PlanCreate {
		t.Fatalf("coder role = %+v, want PlanCreate", plan.Roles[1])
	}
	if plan.Roles[2].Status != PlanBlocked {
		t.Fatalf("reviewer role = %+v, want PlanBlocked", plan.Roles[2])
	}

	// Untrusted repo-local profile must block all roles.
	prof.Source = SourceRepoLocal
	prof.Trusted = false
	untrustedPlan := ValidatePreflight(prof, available, nil)
	if untrustedPlan.Valid {
		t.Fatalf("expected untrusted plan to be invalid")
	}
	for _, r := range untrustedPlan.Roles {
		if r.Status != PlanBlocked {
			t.Fatalf("expected blocked role for untrusted profile, got %+v", r)
		}
	}
}
