package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

type fakeProfileControlClient struct {
	*fakeControlPlaneClient
	profiles []profile.Profile
	started  []string
}

func (f *fakeProfileControlClient) Profiles(_ context.Context, _ app.ProfilesRequest) (app.ProfilesResult, error) {
	return app.ProfilesResult{Profiles: f.profiles}, nil
}

func (f *fakeProfileControlClient) StartProfile(_ context.Context, req app.StartProfileRequest) (app.StartProfileResult, error) {
	if !req.DryRun {
		f.started = append(f.started, req.Name)
	}
	return app.StartProfileResult{
		Result: profile.StartResult{
			ProfileName:   req.Name,
			WorkspacePath: "/tmp/ws",
			DryRun:        req.DryRun,
			Roles: []profile.RoleOutcome{
				{Role: "coder", Agent: agent.ID("opencode"), Status: profile.OutcomeStarted, SessionID: "s-1"},
			},
		},
	}, nil
}

func (f *fakeProfileControlClient) TrustProfile(_ context.Context, req app.TrustProfileRequest) (app.TrustProfileResult, error) {
	return app.TrustProfileResult{CanonicalPath: req.WorkspacePath}, nil
}

func TestMCPProfileToolsReadOnlyAndGatedMutation(t *testing.T) {
	wsDir := t.TempDir()
	fc := &fakeProfileControlClient{
		fakeControlPlaneClient: &fakeControlPlaneClient{},
		profiles: []profile.Profile{
			{
				Version:       1,
				Name:          "triad",
				Path:          wsDir,
				CanonicalPath: wsDir,
				Source:        profile.SourceUserConfig,
				Trusted:       true,
				Sessions:      []profile.RoleSpec{{Role: "coder", Agent: "opencode"}},
			},
			{
				Version:       1,
				Name:          "untrusted-repo",
				Path:          wsDir,
				CanonicalPath: wsDir,
				Source:        profile.SourceRepoLocal,
				Trusted:       false,
				Sessions:      []profile.RoleSpec{{Role: "coder", Agent: "opencode"}},
			},
		},
	}

	// 1. Read-only server allows list_profiles & preview_profile, blocks start_profile.
	ro := true
	roPolicy, err := NewPolicyEngine(config.MCP{ReadOnly: &ro})
	if err != nil {
		t.Fatal(err)
	}
	srvRO := NewServer(ServerOptions{Policy: roPolicy})
	RegisterReadTools(srvRO, fc)
	RegisterMutationTools(srvRO, fc)

	resp, _, err := srvRO.HandleMessage(context.Background(), Message{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"list_profiles","arguments":{}}`),
	})
	if err != nil || resp.Error != nil {
		t.Fatalf("list_profiles failed: resp=%+v err=%v", resp, err)
	}

	respStartRO, _, _ := srvRO.HandleMessage(context.Background(), Message{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`2`),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"start_profile","arguments":{"name":"triad"}}`),
	})
	if respStartRO.Error == nil || !strings.Contains(respStartRO.Error.Message, "approval required") {
		t.Fatalf("expected approval required in read-only mode, got %+v", respStartRO)
	}

	// 2. Mutation-enabled server with workspace allowlist allows trusted triad, blocks untrusted-repo.
	rw := false
	rwPolicy, err := NewPolicyEngine(config.MCP{
		ReadOnly:          &rw,
		AllowedWorkspaces: []string{wsDir},
		AllowedAgents:     []string{"opencode"},
	})
	if err != nil {
		t.Fatal(err)
	}
	srvRW := NewServer(ServerOptions{Policy: rwPolicy, Idempotency: NewIdempotencyManager(5 * time.Minute)})
	RegisterReadTools(srvRW, fc)
	RegisterMutationTools(srvRW, fc)

	respUntrusted, _, _ := srvRW.HandleMessage(context.Background(), Message{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`3`),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"start_profile","arguments":{"name":"untrusted-repo"}}`),
	})
	bUntrusted, _ := json.Marshal(respUntrusted.Result)
	if !strings.Contains(string(bUntrusted), "untrusted") {
		t.Fatalf("expected untrusted rejection, got %s", string(bUntrusted))
	}

	respTrusted, _, _ := srvRW.HandleMessage(context.Background(), Message{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`4`),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"start_profile","arguments":{"name":"triad","request_id":"req-1"}}`),
	})
	if respTrusted.Error != nil || len(fc.started) != 1 {
		t.Fatalf("expected trusted start_profile to succeed, got resp=%+v started=%v", respTrusted, fc.started)
	}
}
