//go:build linux

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/ipc"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/workspace"
)

type cliWorkspacesClient struct {
	app.Client
}

func (cliWorkspacesClient) Workspaces(context.Context, app.WorkspacesRequest) (app.WorkspacesResult, error) {
	ws, _ := workspace.New("/home/tester/project")
	ws, _ = ws.WithGit(workspace.Git{
		Root:   "/home/tester/project",
		Branch: "main",
		Dirty:  true,
	})
	return app.WorkspacesResult{
		Authority:  session.AuthorityLive,
		ObservedAt: time.Now().UTC(),
		Workspaces: []workspace.WorkspaceSummary{
			{
				Workspace:      ws,
				Git:            &workspace.Git{Root: "/home/tester/project", Branch: "main", Dirty: true},
				ActiveCount:    1,
				TotalCount:     2,
				SessionIDs:     []string{"s-1", "s-2"},
				LastObservedAt: time.Now().UTC(),
			},
		},
	}, nil
}

func TestWorkspaceListJSON(t *testing.T) {
	paths := config.Paths{StateDir: t.TempDir()}
	claim, err := ipc.BootstrapPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ipc.NewServer(claim, cliWorkspacesClient{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()

	var stdout, stderr bytes.Buffer
	root := NewRoot(Options{
		Paths:  paths,
		Config: config.Default(),
		Stdin:  bytes.NewReader(nil),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	root.SetArgs([]string{"workspace", "list", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var doc workspacesDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json %s: %v", stdout.String(), err)
	}
	if doc.Command != "workspaces" || doc.Authority != session.AuthorityLive {
		t.Fatalf("unexpected doc header: %+v", doc)
	}
	if len(doc.Workspaces) != 1 || doc.Workspaces[0].Path != "/home/tester/project" {
		t.Fatalf("unexpected workspaces: %+v", doc.Workspaces)
	}
	if doc.Workspaces[0].Git == nil || doc.Workspaces[0].Git.Branch != "main" || !doc.Workspaces[0].Git.Dirty {
		t.Fatalf("unexpected git info: %+v", doc.Workspaces[0].Git)
	}
}

func TestWorkspaceListHumanTable(t *testing.T) {
	paths := config.Paths{StateDir: t.TempDir()}
	claim, err := ipc.BootstrapPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ipc.NewServer(claim, cliWorkspacesClient{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()

	var stdout, stderr bytes.Buffer
	root := NewRoot(Options{
		Paths:  paths,
		Config: config.Default(),
		Stdin:  bytes.NewReader(nil),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	root.SetArgs([]string{"workspace", "list"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	outStr := stdout.String()
	if !strings.Contains(outStr, "WORKSPACE\tGIT\tACTIVE\tTOTAL\tSESSIONS") {
		t.Fatalf("missing table header in output:\n%s", outStr)
	}
	if !strings.Contains(outStr, "/home/tester/project\tmain*\t1\t2\ts-1, s-2") {
		t.Fatalf("missing expected row in output:\n%s", outStr)
	}
}

func TestWorkspacesAlias(t *testing.T) {
	paths := config.Paths{StateDir: t.TempDir()}
	claim, err := ipc.BootstrapPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ipc.NewServer(claim, cliWorkspacesClient{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()

	var stdout, stderr bytes.Buffer
	root := NewRoot(Options{
		Paths:  paths,
		Config: config.Default(),
		Stdin:  bytes.NewReader(nil),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	root.SetArgs([]string{"workspaces", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var doc workspacesDocument
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json %s: %v", stdout.String(), err)
	}
	if len(doc.Workspaces) != 1 {
		t.Fatalf("expected 1 workspace via alias, got %d", len(doc.Workspaces))
	}
}

type cliProfileClient struct {
	cliWorkspacesClient
}

func (cliProfileClient) Profiles(_ context.Context, _ app.ProfilesRequest) (app.ProfilesResult, error) {
	return app.ProfilesResult{
		Profiles: []profile.Profile{
			{
				Version:       1,
				Name:          "triad",
				CanonicalPath: "/home/tester/project",
				Source:        profile.SourceUserConfig,
				Trusted:       true,
				Sessions: []profile.RoleSpec{
					{Role: "planner", Agent: agent.ID("claude")},
					{Role: "coder", Agent: agent.ID("opencode")},
				},
			},
		},
	}, nil
}

func (cliProfileClient) StartProfile(_ context.Context, req app.StartProfileRequest) (app.StartProfileResult, error) {
	status := profile.OutcomeStarted
	if req.DryRun {
		status = profile.OutcomeSkipped
	}
	return app.StartProfileResult{
		Result: profile.StartResult{
			ProfileName:   req.Name,
			WorkspacePath: "/home/tester/project",
			DryRun:        req.DryRun,
			Roles: []profile.RoleOutcome{
				{Role: "planner", Agent: agent.ID("claude"), Status: status},
				{Role: "coder", Agent: agent.ID("opencode"), Status: status},
			},
		},
	}, nil
}

func (cliProfileClient) TrustProfile(_ context.Context, req app.TrustProfileRequest) (app.TrustProfileResult, error) {
	return app.TrustProfileResult{CanonicalPath: req.WorkspacePath}, nil
}

func TestWorkspaceProfileSubcommands(t *testing.T) {
	paths := config.Paths{StateDir: t.TempDir()}
	claim, err := ipc.BootstrapPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ipc.NewServer(claim, cliProfileClient{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()

	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		root := NewRoot(Options{
			Paths:  paths,
			Config: config.Default(),
			Stdin:  bytes.NewReader(nil),
			Stdout: &stdout,
			Stderr: &stderr,
		})
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatalf("%v failed: %v", args, err)
		}
		return stdout.String()
	}

	out := run("workspace", "profiles")
	if !strings.Contains(out, "triad\tuser_config\ttrue\t2\t/home/tester/project") {
		t.Fatalf("unexpected profiles output:\n%s", out)
	}

	dryOut := run("workspace", "start", "triad", "--dry-run")
	if !strings.Contains(dryOut, "[DRY-RUN] profile=triad") || !strings.Contains(dryOut, "planner\tclaude\tskipped") {
		t.Fatalf("unexpected dry-run output:\n%s", dryOut)
	}

	trustOut := run("workspace", "trust", "/home/tester/project")
	if !strings.Contains(trustOut, "Trusted repo-local profiles for /home/tester/project") {
		t.Fatalf("unexpected trust output:\n%s", trustOut)
	}
}
