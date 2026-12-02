//go:build linux

package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/automation"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/ipc"
)

type cliAutomationClient struct {
	cliProfileClient
	paused bool
}

func (c *cliAutomationClient) AutomationStatus(_ context.Context) (automation.StatusReport, error) {
	return automation.StatusReport{
		Enabled: true,
		Paused:  c.paused,
	}, nil
}

func (c *cliAutomationClient) AutomationPause(_ context.Context, req app.AutomationPauseRequest) (automation.StatusReport, error) {
	c.paused = req.Paused
	return automation.StatusReport{
		Enabled: true,
		Paused:  c.paused,
	}, nil
}

func (c *cliAutomationClient) TriggerAutomation(_ context.Context, req app.AutomationTriggerRequest) (app.AutomationTriggerResult, error) {
	return app.AutomationTriggerResult{
		Outcomes: []automation.Outcome{
			{EventID: req.Event.ID, RuleID: "r1", Profile: "triad", Status: automation.OutcomeSuggested, Reason: "profile ready to start"},
		},
	}, nil
}

func TestAutomationSubcommands(t *testing.T) {
	paths := config.Paths{StateDir: t.TempDir()}
	claim, err := ipc.BootstrapPaths(paths)
	if err != nil {
		t.Fatal(err)
	}
	client := &cliAutomationClient{}
	server, err := ipc.NewServer(claim, client)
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

	if out := run("automation", "status"); !strings.Contains(out, "enabled=true paused=false") {
		t.Fatalf("unexpected status output: %s", out)
	}
	if out := run("automation", "pause"); !strings.Contains(out, "paused=true") {
		t.Fatalf("unexpected pause output: %s", out)
	}
	if out := run("automation", "resume"); !strings.Contains(out, "paused=false") {
		t.Fatalf("unexpected resume output: %s", out)
	}
	if out := run("automation", "trigger", "--type", "workspace.opened", "--event-id", "ev-1"); !strings.Contains(out, "status=suggested") {
		t.Fatalf("unexpected trigger output: %s", out)
	}
}
