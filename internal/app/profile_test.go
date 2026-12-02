package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

func TestServiceProfilesDryRunStartAndTrust(t *testing.T) {
	h := newHarness(t)
	ws := t.TempDir()
	stateDir := t.TempDir()
	h.resolver.known[ws] = ws
	h.provider.command = mustCommand(t, filepath.Join(ws, "opencode"))

	cfg := config.Default()
	cfg.Profiles = []config.Profile{
		{
			Version: 1,
			Name:    "pair",
			Path:    ws,
			Sessions: []config.ProfileSession{
				{Role: "planner", Agent: "opencode"},
				{Role: "coder", Agent: "opencode"},
			},
		},
	}
	h.svc.cfg = cfg
	h.svc.stateDir = stateDir

	ctx := context.Background()
	dry, err := h.svc.StartProfile(ctx, StartProfileRequest{Name: "pair", DryRun: true})
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if !dry.Result.DryRun || len(dry.Result.Roles) != 2 {
		t.Fatalf("unexpected dry-run result: %+v", dry.Result)
	}

	res, err := h.svc.StartProfile(ctx, StartProfileRequest{Name: "pair"})
	if err != nil {
		t.Fatalf("StartProfile: %v", err)
	}
	if res.Result.PartialFailure || len(res.Result.Roles) != 2 {
		t.Fatalf("unexpected start result: %+v", res.Result)
	}
	if res.Result.Roles[0].Status != profile.OutcomeStarted || res.Result.Roles[1].Status != profile.OutcomeStarted {
		t.Fatalf("expected both roles started: %+v", res.Result.Roles)
	}

	// Idempotent second call reuses existing sessions.
	res2, err := h.svc.StartProfile(ctx, StartProfileRequest{Name: "pair"})
	if err != nil {
		t.Fatalf("StartProfile second: %v", err)
	}
	if res2.Result.Roles[0].Status != profile.OutcomeExisting || res2.Result.Roles[1].Status != profile.OutcomeExisting {
		t.Fatalf("expected existing on second call: %+v", res2.Result.Roles)
	}

	// Repo-local profile is blocked until explicitly trusted.
	repoWS := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoWS, ".asd"), 0o755); err != nil {
		t.Fatal(err)
	}
	repoYAML := []byte("profiles:\n  - version: 1\n    name: repo-pair\n    sessions:\n      - role: coder\n        agent: opencode\n")
	if err := os.WriteFile(filepath.Join(repoWS, profile.RepoProfileRelPath), repoYAML, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.StartProfile(ctx, StartProfileRequest{Name: "repo-pair", WorkspacePaths: []string{repoWS}}); err == nil {
		t.Fatalf("expected untrusted repo-local profile to be rejected")
	}
	if _, err := h.svc.TrustProfile(ctx, TrustProfileRequest{WorkspacePath: repoWS}); err != nil {
		t.Fatalf("TrustProfile: %v", err)
	}
	h.resolver.known[repoWS] = repoWS
	resRepo, err := h.svc.StartProfile(ctx, StartProfileRequest{Name: "repo-pair", WorkspacePaths: []string{repoWS}})
	if err != nil {
		t.Fatalf("StartProfile after trust: %v", err)
	}
	if resRepo.Result.Roles[0].Status != profile.OutcomeStarted {
		t.Fatalf("expected started after trust, got %+v", resRepo.Result.Roles[0])
	}
}
