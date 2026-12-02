package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadAbsentConfigUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.General.RefreshInterval != "2s" || cfg.Terminal.Scrollback != 10000 || cfg.Terminal.MaxInputQueue != 65536 {
		t.Fatalf("defaults = %+v", cfg)
	}
	if cfg.Retention.MaxAttemptsPerSession != 50 || cfg.Retention.MaxEvents != 10000 || cfg.Retention.MaxEventAge != "720h" || cfg.Retention.MaxFinishedSessionAge != "2160h" {
		t.Fatalf("retention defaults = %+v", cfg.Retention)
	}
	if !cfg.MCP.Enabled || !cfg.MCP.IsReadOnly() || cfg.MCP.MaxOutputBytes != 65536 || cfg.MCP.RateLimitPerMinute != 120 {
		t.Fatalf("mcp defaults = %+v", cfg.MCP)
	}
	if len(cfg.Agents) != 0 || len(cfg.Workspaces) != 0 {
		t.Fatalf("defaults should declare nothing: %+v", cfg)
	}
}

func TestParseValidConfig(t *testing.T) {
	cfg, err := Parse([]byte(`
general:
  refresh_interval: 3s
  session_backend: pty
discovery:
  extra_paths:
    - /opt/agents/bin
agents:
  - id: opencode
    name: OpenCode
    executable: /usr/local/bin/opencode
    args: ["--serve", "--model", "default"]
workspaces:
  - path: ~/Kestrel
terminal:
  scrollback: 5000
  max_input_queue: 4096
retention:
  max_attempts_per_session: 20
  max_events: 5000
  max_event_age: 168h
  max_finished_session_age: 720h
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.General.RefreshInterval != "3s" || cfg.Terminal.Scrollback != 5000 {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.Retention.MaxAttemptsPerSession != 20 || cfg.Retention.MaxEvents != 5000 {
		t.Fatalf("retention = %+v", cfg.Retention)
	}
	if eventAge, err := cfg.Retention.EventAgeDuration(); err != nil || eventAge != 168*time.Hour {
		t.Fatalf("EventAgeDuration = %v, %v", eventAge, err)
	}
	if sessAge, err := cfg.Retention.FinishedSessionAgeDuration(); err != nil || sessAge != 720*time.Hour {
		t.Fatalf("FinishedSessionAgeDuration = %v, %v", sessAge, err)
	}
	if len(cfg.Agents) != 1 || cfg.Agents[0].ID != "opencode" || cfg.Agents[0].Args[1] != "--model" {
		t.Fatalf("agents = %+v", cfg.Agents)
	}
	d, err := cfg.RefreshDuration()
	if err != nil || d != 3*time.Second {
		t.Fatalf("RefreshDuration = %v, %v", d, err)
	}
}

func TestParseRejectsUnknownKey(t *testing.T) {
	_, err := Parse([]byte("refresh_interval: 2s\nunknown_key: true\n"))
	if err == nil || !strings.Contains(err.Error(), "unknown_key") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsDuplicateYAMLDocument(t *testing.T) {
	_, err := Parse([]byte("general:\n  refresh_interval: 2s\n---\ngeneral:\n  refresh_interval: 3s\n"))
	if err == nil || !strings.Contains(err.Error(), "multiple documents") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsDuplicateKeys(t *testing.T) {
	_, err := Parse([]byte("general:\n  refresh_interval: 2s\n  refresh_interval: 3s\n"))
	if err == nil || !strings.Contains(err.Error(), "duplicate key") {
		t.Fatalf("err = %v", err)
	}
	nested := `
agents:
  - id: a
    id: b
    name: n
    executable: /bin/true
`
	if _, err := Parse([]byte(nested)); err == nil || !strings.Contains(err.Error(), "duplicate key") {
		t.Fatalf("nested err = %v", err)
	}
}

func TestParseRejectsInvalidRetention(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "invalid max_attempts_per_session",
			yaml: "retention:\n  max_attempts_per_session: 0\n",
			want: "retention.max_attempts_per_session",
		},
		{
			name: "negative max_events",
			yaml: "retention:\n  max_events: -5\n",
			want: "retention.max_events",
		},
		{
			name: "malformed max_event_age",
			yaml: "retention:\n  max_event_age: invalid\n",
			want: "retention.max_event_age",
		},
		{
			name: "negative max_finished_session_age",
			yaml: "retention:\n  max_finished_session_age: -10h\n",
			want: "retention.max_finished_session_age",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestParseRejectsInvalidDuration(t *testing.T) {
	_, err := Parse([]byte("general:\n  refresh_interval: soon\n"))
	if err == nil || !strings.Contains(err.Error(), "refresh_interval") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsDuplicateAgentIDs(t *testing.T) {
	_, err := Parse([]byte(`
agents:
  - id: opencode
    name: A
    executable: /bin/a
  - id: opencode
    name: B
    executable: /bin/b
`))
	if err == nil || !strings.Contains(err.Error(), "duplicate agent id") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsEmptyExecutable(t *testing.T) {
	_, err := Parse([]byte(`
agents:
  - id: opencode
    name: A
    executable: ""
`))
	if err == nil || !strings.Contains(err.Error(), "executable is empty") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsInvalidAgentID(t *testing.T) {
	_, err := Parse([]byte(`
agents:
  - id: "OpenCode!!"
    name: A
    executable: /bin/a
`))
	if err == nil || !strings.Contains(err.Error(), "agents[0].id") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseErrorNamesFileAndKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("terminal:\n  scrollback: -3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error should name the file: %v", err)
	}
}

func TestLoadPresentInvalidConfigFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("general:\n  refresh_interval: nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("invalid config must not silently fall back to defaults")
	}
}

func TestParseRejectsNonPositiveRefreshInterval(t *testing.T) {
	for _, d := range []string{"0s", "-1s"} {
		_, err := Parse([]byte("general:\n  refresh_interval: " + d + "\n"))
		if err == nil || !strings.Contains(err.Error(), "refresh_interval") {
			t.Fatalf("%s: err = %v", d, err)
		}
	}
}

func TestParseRejectsMalformedTrailingYAMLDocument(t *testing.T) {
	_, err := Parse([]byte("general:\n  refresh_interval: 2s\n---\n: [unclosed\n"))
	if err == nil || !strings.Contains(err.Error(), "malformed trailing") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseMCPConfig(t *testing.T) {
	cfg, err := Parse([]byte(`
mcp:
  enabled: true
  read_only: false
  allowed_tools:
    - list_sessions
    - get_session
  allowed_workspaces:
    - /home/user/work
  allowed_agents:
    - opencode
  max_output_bytes: 32768
  rate_limit_per_minute: 60
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !cfg.MCP.Enabled {
		t.Fatalf("expected enabled")
	}
	if cfg.MCP.IsReadOnly() {
		t.Fatalf("expected read_only false")
	}
	if len(cfg.MCP.AllowedTools) != 2 || cfg.MCP.AllowedTools[0] != "list_sessions" {
		t.Fatalf("allowed_tools = %+v", cfg.MCP.AllowedTools)
	}
	if len(cfg.MCP.AllowedWorkspaces) != 1 || cfg.MCP.AllowedWorkspaces[0] != "/home/user/work" {
		t.Fatalf("allowed_workspaces = %+v", cfg.MCP.AllowedWorkspaces)
	}
	if len(cfg.MCP.AllowedAgents) != 1 || cfg.MCP.AllowedAgents[0] != "opencode" {
		t.Fatalf("allowed_agents = %+v", cfg.MCP.AllowedAgents)
	}
	if cfg.MCP.MaxOutputBytes != 32768 || cfg.MCP.RateLimitPerMinute != 60 {
		t.Fatalf("bounds = %+v", cfg.MCP)
	}
}

func TestMCPValidationRejections(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		err  string
	}{
		{
			name: "negative max_output_bytes",
			yaml: "mcp:\n  max_output_bytes: -1\n",
			err:  "mcp.max_output_bytes",
		},
		{
			name: "negative rate_limit_per_minute",
			yaml: "mcp:\n  rate_limit_per_minute: -1\n",
			err:  "mcp.rate_limit_per_minute",
		},
		{
			name: "empty tool name",
			yaml: "mcp:\n  allowed_tools:\n    - \"   \"\n",
			err:  "mcp.allowed_tools",
		},
		{
			name: "empty workspace path",
			yaml: "mcp:\n  allowed_workspaces:\n    - \"\"\n",
			err:  "mcp.allowed_workspaces",
		},
		{
			name: "empty agent id",
			yaml: "mcp:\n  allowed_agents:\n    - \" \"\n",
			err:  "mcp.allowed_agents",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("expected error containing %q, got %v", tc.err, err)
			}
		})
	}
}

func TestProfilesAndAutomationDefaultsAndParse(t *testing.T) {
	def := Default()
	if def.Automation.Enabled {
		t.Fatalf("automation must be disabled by default")
	}
	if def.Automation.Cooldown != "30s" || def.Automation.MaxConcurrent != 1 {
		t.Fatalf("automation defaults = %+v", def.Automation)
	}
	if len(def.Profiles) != 0 || len(def.Automation.TrustedRepoProfiles) != 0 || len(def.Automation.Rules) != 0 {
		t.Fatalf("profiles/automation slices should be empty by default")
	}

	cfg, err := Parse([]byte(`
profiles:
  - version: 1
    name: backend-dev
    path: ~/work/api
    sessions:
      - role: planner
        agent: claude
        name: API Planner
      - role: coder
        agent: opencode
        args: ["--model", "default"]
automation:
  enabled: true
  cooldown: 45s
  max_concurrent: 2
  trusted_repo_profiles:
    - /home/user/work/api
  rules:
    - id: on-open-api
      enabled: true
      trigger: workspace.opened
      profile: backend-dev
      mode: suggest
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(cfg.Profiles) != 1 || cfg.Profiles[0].Name != "backend-dev" || len(cfg.Profiles[0].Sessions) != 2 {
		t.Fatalf("profiles = %+v", cfg.Profiles)
	}
	if !cfg.Automation.Enabled || cfg.Automation.MaxConcurrent != 2 || len(cfg.Automation.Rules) != 1 {
		t.Fatalf("automation = %+v", cfg.Automation)
	}
	d, err := cfg.Automation.CooldownDuration()
	if err != nil || d != 45*time.Second {
		t.Fatalf("CooldownDuration = %v, %v", d, err)
	}
}

func TestProfilesAndAutomationValidationRejections(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		err  string
	}{
		{
			name: "unsupported profile version",
			yaml: "profiles:\n  - version: 2\n    name: p1\n    path: /tmp/w\n    sessions:\n      - role: r1\n        agent: claude\n",
			err:  "profiles[0].version",
		},
		{
			name: "duplicate profile name",
			yaml: "profiles:\n  - name: p1\n    path: /tmp/w1\n    sessions:\n      - role: r1\n        agent: claude\n  - name: p1\n    path: /tmp/w2\n    sessions:\n      - role: r1\n        agent: codex\n",
			err:  "duplicate profile name",
		},
		{
			name: "empty sessions",
			yaml: "profiles:\n  - name: p1\n    path: /tmp/w1\n    sessions: []\n",
			err:  "profiles[0].sessions",
		},
		{
			name: "duplicate role",
			yaml: "profiles:\n  - name: p1\n    path: /tmp/w1\n    sessions:\n      - role: r1\n        agent: claude\n      - role: r1\n        agent: codex\n",
			err:  "duplicate role",
		},
		{
			name: "invalid automation cooldown",
			yaml: "automation:\n  cooldown: 0s\n",
			err:  "automation.cooldown",
		},
		{
			name: "unsupported trigger",
			yaml: "automation:\n  rules:\n    - id: r1\n      trigger: filesystem.scan\n      profile: p1\n",
			err:  "unsupported trigger",
		},
		{
			name: "unsupported mode",
			yaml: "automation:\n  rules:\n    - id: r1\n      trigger: workspace.opened\n      profile: p1\n      mode: kill_all\n",
			err:  "unsupported mode",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("expected error containing %q, got %v", tc.err, err)
			}
		})
	}
}
