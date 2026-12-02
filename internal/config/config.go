package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"go.yaml.in/yaml/v3"
)

// Config is the user-edited, strict-parsed configuration. Unknown keys,
// duplicate keys/IDs, bad durations and empty executables are refused with
// file/key errors; nothing in here is an environment dump and nothing here
// is persisted as session state (that belongs to state.json).
type Config struct {
	// General holds the dashboard-wide knobs.
	General General `yaml:"general"`
	// Discovery holds PATH-adjacent knobs.
	Discovery Discovery `yaml:"discovery"`
	// Agents are the declared launchable agents, explicitly listed.
	Agents []Agent `yaml:"agents"`
	// Workspaces are the explicitly declared workspaces.
	Workspaces []Workspace `yaml:"workspaces"`
	// Terminal bounds the interactive terminal resources.
	Terminal Terminal `yaml:"terminal"`
	// Retention configures session attempt and event journal retention limits.
	Retention Retention `yaml:"retention"`
	// MCP configures the Model Context Protocol server.
	MCP MCP `yaml:"mcp"`
	// Profiles defines declarative workspace session topologies.
	Profiles []Profile `yaml:"profiles"`
	// Automation configures opt-in daemon triggers for workspace profiles.
	Automation Automation `yaml:"automation"`
}

// General holds the dashboard-wide runtime knobs.
type General struct {
	// RefreshInterval is how often the dashboard re-reads metadata, e.g. "2s".
	RefreshInterval string `yaml:"refresh_interval"`
	// SessionBackend selects the terminal backend; only "pty" is supported.
	SessionBackend string `yaml:"session_backend"`
}

// Discovery configures how Stage 04 probes for agent executables.
type Discovery struct {
	// ExtraPaths are additional directories scanned after PATH.
	ExtraPaths []string `yaml:"extra_paths"`
}

// Agent is one explicitly declared agent command.
type Agent struct {
	// ID is the stable agent identity (internal/agent grammar).
	ID string `yaml:"id"`
	// Name is the user-visible label.
	Name string `yaml:"name"`
	// Executable is the binary path or PATH name; literal, never a shell string.
	Executable string `yaml:"executable"`
	// Args is a literal argv array; it is never shell-split or eval'd.
	Args []string `yaml:"args"`
}

// Workspace is one explicitly declared workspace.
type Workspace struct {
	// Path is the workspace directory; `~` expansion happens at resolve time.
	Path string `yaml:"path"`
}

// Terminal bounds the interactive terminal resources for one session.
type Terminal struct {
	// Scrollback bounds the retained terminal history lines.
	Scrollback int `yaml:"scrollback"`
	// MaxInputQueue bounds queued input bytes before back-pressure.
	MaxInputQueue int `yaml:"max_input_queue"`
}

// Retention configures history and event persistence bounds.
type Retention struct {
	// MaxAttemptsPerSession caps retained terminal attempts per session.
	MaxAttemptsPerSession int `yaml:"max_attempts_per_session"`
	// MaxEvents caps retained journal events.
	MaxEvents int `yaml:"max_events"`
	// MaxEventAge is the TTL duration for journal events, e.g. "720h".
	MaxEventAge string `yaml:"max_event_age"`
	// MaxFinishedSessionAge is the TTL duration for finished sessions, e.g. "2160h".
	MaxFinishedSessionAge string `yaml:"max_finished_session_age"`
}

// MCP configures the Model Context Protocol control plane server.
type MCP struct {
	// Enabled indicates if MCP server entrypoints are active.
	Enabled bool `yaml:"enabled"`
	// ReadOnly forces read-only mode, rejecting all mutation tools.
	// Default is true when absent or unset.
	ReadOnly *bool `yaml:"read_only"`
	// AllowedTools explicitly whitelists which tools can be invoked.
	// If empty, all read tools are allowed (and mutation tools if read_only is false).
	AllowedTools []string `yaml:"allowed_tools"`
	// AllowedWorkspaces restrains session mutations or operations to canonical directories.
	AllowedWorkspaces []string `yaml:"allowed_workspaces"`
	// AllowedAgents limits which agent IDs can be launched or inspected.
	AllowedAgents []string `yaml:"allowed_agents"`
	// MaxOutputBytes limits the maximum terminal or screen output bytes returned in a single tool call.
	MaxOutputBytes int `yaml:"max_output_bytes"`
	// RateLimitPerMinute limits tool invocations per minute (0 = unlimited).
	RateLimitPerMinute int `yaml:"rate_limit_per_minute"`
}

// IsReadOnly returns true if read-only mode is active (defaulting to true).
func (m MCP) IsReadOnly() bool {
	if m.ReadOnly == nil {
		return true
	}
	return *m.ReadOnly
}

// Profile defines a declarative workspace session topology.
type Profile struct {
	// Version is the profile schema version (1).
	Version int `yaml:"version"`
	// Name is the unique profile identifier.
	Name string `yaml:"name"`
	// Path is the workspace directory; `~` expansion happens at resolve time.
	Path string `yaml:"path"`
	// Sessions defines the role topologies to launch in the workspace.
	Sessions []ProfileSession `yaml:"sessions"`
}

// ProfileSession defines one role within a workspace profile.
type ProfileSession struct {
	// Role is the stable role identifier within the profile.
	Role string `yaml:"role"`
	// Agent is the configured agent ID to launch.
	Agent string `yaml:"agent"`
	// Name overrides the display session name (optional).
	Name string `yaml:"name"`
	// Args provides optional literal argv extras (never shell-split).
	Args []string `yaml:"args"`
}

// Automation configures opt-in daemon triggers for workspace profiles.
type Automation struct {
	// Enabled globally enables opt-in automation triggers (default: false).
	Enabled bool `yaml:"enabled"`
	// Cooldown is the minimum duration between trigger firings for the same profile (default: "30s").
	Cooldown string `yaml:"cooldown"`
	// MaxConcurrent caps concurrent automated profile launches (default: 1).
	MaxConcurrent int `yaml:"max_concurrent"`
	// TrustedRepoProfiles lists workspace paths whose repo-local profiles are explicitly trusted.
	TrustedRepoProfiles []string `yaml:"trusted_repo_profiles"`
	// Rules defines explicit opt-in trigger bindings.
	Rules []AutomationRule `yaml:"rules"`
}

// CooldownDuration parses the automation cooldown duration.
func (a Automation) CooldownDuration() (time.Duration, error) {
	if a.Cooldown == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(a.Cooldown)
	if err != nil {
		return 0, fmt.Errorf("automation.cooldown %q is not a valid duration (example: \"30s\"): %w", a.Cooldown, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("automation.cooldown must be positive, got %q", a.Cooldown)
	}
	return d, nil
}

// AutomationRule binds an explicit ASD event trigger to a profile action.
type AutomationRule struct {
	// ID is the unique rule identifier.
	ID string `yaml:"id"`
	// Enabled opts this specific rule in (default: false).
	Enabled bool `yaml:"enabled"`
	// Trigger is the supported ASD event trigger: "workspace.opened" or "profile.requested".
	Trigger string `yaml:"trigger"`
	// Profile is the target profile name.
	Profile string `yaml:"profile"`
	// Mode is "suggest" (default) or "auto_start".
	Mode string `yaml:"mode"`
}

// Default returns the small documented defaults used when config.yaml is
// absent. Nothing in the default writes secrets or points at a real state
// directory: it is inert until a store opens under it.
func Default() Config {
	return Config{
		General:    General{RefreshInterval: "2s", SessionBackend: "pty"},
		Discovery:  Discovery{ExtraPaths: []string{}},
		Agents:     []Agent{},
		Workspaces: []Workspace{},
		Terminal:   Terminal{Scrollback: 10000, MaxInputQueue: 65536},
		Retention: Retention{
			MaxAttemptsPerSession: 50,
			MaxEvents:             10000,
			MaxEventAge:           "720h",
			MaxFinishedSessionAge: "2160h",
		},
		MCP: MCP{
			Enabled:            true,
			ReadOnly:           boolPtr(true),
			AllowedTools:       []string{},
			AllowedWorkspaces:  []string{},
			AllowedAgents:      []string{},
			MaxOutputBytes:     65536,
			RateLimitPerMinute: 120,
		},
		Profiles: []Profile{},
		Automation: Automation{
			Enabled:             false,
			Cooldown:            "30s",
			MaxConcurrent:       1,
			TrustedRepoProfiles: []string{},
			Rules:               []AutomationRule{},
		},
	}
}

func boolPtr(v bool) *bool { return &v }

// EventAgeDuration parses the max event retention age duration.
func (r Retention) EventAgeDuration() (time.Duration, error) {
	if r.MaxEventAge == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(r.MaxEventAge)
	if err != nil {
		return 0, fmt.Errorf("retention.max_event_age %q is not a valid duration (example: \"720h\"): %w", r.MaxEventAge, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("retention.max_event_age must be positive, got %q", r.MaxEventAge)
	}
	return d, nil
}

// FinishedSessionAgeDuration parses the max finished session age duration.
func (r Retention) FinishedSessionAgeDuration() (time.Duration, error) {
	if r.MaxFinishedSessionAge == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(r.MaxFinishedSessionAge)
	if err != nil {
		return 0, fmt.Errorf("retention.max_finished_session_age %q is not a valid duration (example: \"2160h\"): %w", r.MaxFinishedSessionAge, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("retention.max_finished_session_age must be positive, got %q", r.MaxFinishedSessionAge)
	}
	return d, nil
}

// RefreshDuration parses the refresh setting.
func (c Config) RefreshDuration() (time.Duration, error) {
	d, err := time.ParseDuration(c.General.RefreshInterval)
	if err != nil {
		return 0, fmt.Errorf("general.refresh_interval %q is not a valid duration (example: \"2s\"): %w", c.General.RefreshInterval, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("general.refresh_interval must be positive, got %q", c.General.RefreshInterval)
	}
	return d, nil
}

// Validate checks the schema semantically: durations, agent IDs, duplicate
// IDs, empty executables, terminal bounds. It names the offending key and a
// fix so a bad config fails before any agent runs.
func (c Config) Validate() error {
	if _, err := c.RefreshDuration(); err != nil {
		return err
	}
	if c.General.SessionBackend != "pty" {
		return fmt.Errorf("general.session_backend must be \"pty\", got %q", c.General.SessionBackend)
	}
	if c.Terminal.Scrollback <= 0 {
		return fmt.Errorf("terminal.scrollback must be positive, got %d", c.Terminal.Scrollback)
	}
	if c.Terminal.MaxInputQueue <= 0 {
		return fmt.Errorf("terminal.max_input_queue must be positive, got %d", c.Terminal.MaxInputQueue)
	}
	if c.Retention.MaxAttemptsPerSession <= 0 {
		return fmt.Errorf("retention.max_attempts_per_session must be positive, got %d", c.Retention.MaxAttemptsPerSession)
	}
	if c.Retention.MaxEvents <= 0 {
		return fmt.Errorf("retention.max_events must be positive, got %d", c.Retention.MaxEvents)
	}
	if _, err := c.Retention.EventAgeDuration(); err != nil {
		return err
	}
	if _, err := c.Retention.FinishedSessionAgeDuration(); err != nil {
		return err
	}
	seen := map[string]int{}
	for i, a := range c.Agents {
		if err := agent.ID(a.ID).Validate(); err != nil {
			return fmt.Errorf("agents[%d].id: %w", i, err)
		}
		if first, dup := seen[a.ID]; dup {
			return fmt.Errorf("agents[%d].id: duplicate agent id %q (first defined at agents[%d]); use a unique stable id", i, a.ID, first)
		}
		seen[a.ID] = i
		if strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("agents[%d].name: name is empty; set the user-visible label", i)
		}
		if strings.TrimSpace(a.Executable) == "" {
			return fmt.Errorf("agents[%d].executable: executable is empty; set the agent binary path", i)
		}
		for j, arg := range a.Args {
			if strings.ContainsRune(arg, 0) {
				return fmt.Errorf("agents[%d].args[%d]: argument contains a NUL byte", i, j)
			}
		}
	}
	for i, w := range c.Workspaces {
		if strings.TrimSpace(w.Path) == "" {
			return fmt.Errorf("workspaces[%d].path: path is empty", i)
		}
	}
	if c.MCP.MaxOutputBytes < 0 {
		return fmt.Errorf("mcp.max_output_bytes must be non-negative, got %d", c.MCP.MaxOutputBytes)
	}
	if c.MCP.RateLimitPerMinute < 0 {
		return fmt.Errorf("mcp.rate_limit_per_minute must be non-negative, got %d", c.MCP.RateLimitPerMinute)
	}
	for i, t := range c.MCP.AllowedTools {
		if strings.TrimSpace(t) == "" {
			return fmt.Errorf("mcp.allowed_tools[%d]: tool name cannot be empty", i)
		}
	}
	for i, w := range c.MCP.AllowedWorkspaces {
		if strings.TrimSpace(w) == "" {
			return fmt.Errorf("mcp.allowed_workspaces[%d]: workspace path cannot be empty", i)
		}
	}
	for i, a := range c.MCP.AllowedAgents {
		if strings.TrimSpace(a) == "" {
			return fmt.Errorf("mcp.allowed_agents[%d]: agent ID cannot be empty", i)
		}
	}
	seenProfiles := map[string]int{}
	for i, p := range c.Profiles {
		if p.Version != 0 && p.Version != 1 {
			return fmt.Errorf("profiles[%d].version: unsupported version %d (supported: 1)", i, p.Version)
		}
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("profiles[%d].name: name is empty", i)
		}
		if first, dup := seenProfiles[p.Name]; dup {
			return fmt.Errorf("profiles[%d].name: duplicate profile name %q (first defined at profiles[%d])", i, p.Name, first)
		}
		seenProfiles[p.Name] = i
		if strings.TrimSpace(p.Path) == "" {
			return fmt.Errorf("profiles[%d].path: path is empty", i)
		}
		if len(p.Sessions) == 0 {
			return fmt.Errorf("profiles[%d].sessions: at least one session role is required", i)
		}
		seenRoles := map[string]int{}
		for j, s := range p.Sessions {
			if strings.TrimSpace(s.Role) == "" {
				return fmt.Errorf("profiles[%d].sessions[%d].role: role is empty", i, j)
			}
			if first, dup := seenRoles[s.Role]; dup {
				return fmt.Errorf("profiles[%d].sessions[%d].role: duplicate role %q (first defined at sessions[%d])", i, j, s.Role, first)
			}
			seenRoles[s.Role] = j
			if err := agent.ID(s.Agent).Validate(); err != nil {
				return fmt.Errorf("profiles[%d].sessions[%d].agent: %w", i, j, err)
			}
			for k, arg := range s.Args {
				if strings.ContainsRune(arg, 0) {
					return fmt.Errorf("profiles[%d].sessions[%d].args[%d]: argument contains a NUL byte", i, j, k)
				}
			}
		}
	}
	if _, err := c.Automation.CooldownDuration(); err != nil {
		return err
	}
	if c.Automation.MaxConcurrent < 0 {
		return fmt.Errorf("automation.max_concurrent must be non-negative, got %d", c.Automation.MaxConcurrent)
	}
	for i, p := range c.Automation.TrustedRepoProfiles {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("automation.trusted_repo_profiles[%d]: path cannot be empty", i)
		}
	}
	seenRules := map[string]int{}
	for i, r := range c.Automation.Rules {
		if strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("automation.rules[%d].id: rule ID cannot be empty", i)
		}
		if first, dup := seenRules[r.ID]; dup {
			return fmt.Errorf("automation.rules[%d].id: duplicate rule ID %q (first defined at rules[%d])", i, r.ID, first)
		}
		seenRules[r.ID] = i
		switch r.Trigger {
		case "workspace.opened", "profile.requested":
		default:
			return fmt.Errorf("automation.rules[%d].trigger: unsupported trigger %q (allowed: workspace.opened, profile.requested)", i, r.Trigger)
		}
		if strings.TrimSpace(r.Profile) == "" {
			return fmt.Errorf("automation.rules[%d].profile: profile name cannot be empty", i)
		}
		switch r.Mode {
		case "", "suggest", "auto_start":
		default:
			return fmt.Errorf("automation.rules[%d].mode: unsupported mode %q (allowed: suggest, auto_start)", i, r.Mode)
		}
	}
	return nil
}

// ParseError reports a config file that failed to parse or validate. It
// names the file, the key path and the fix, so the failure message is
// actionable without re-reading the schema docs.
type ParseError struct {
	File string
	Key  string
	Err  error
}

func (e *ParseError) Error() string {
	if e.Key == "" {
		return fmt.Sprintf("%s: %v", e.File, e.Err)
	}
	return fmt.Sprintf("%s: %s: %v", e.File, e.Key, e.Err)
}

func (e *ParseError) Unwrap() error { return e.Err }

// Load reads the config file: absent means defaults, present means strict
// parse + validate. A present-but-invalid file never yields defaults: it
// fails so a broken config can never silently run an agent.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, &ParseError{File: path, Err: err}
	}
	cfg, err := Parse(data)
	if err != nil {
		return Config{}, &ParseError{File: path, Err: err}
	}
	return cfg, nil
}

// Parse decodes one YAML document strictly: unknown fields, duplicate keys,
// extra documents, bad durations, duplicate agent IDs, empty executables are
// all refused. Args stay a literal array — no shell word-splitting.
func Parse(data []byte) (Config, error) {
	if err := rejectDuplicateYAMLKeys(data); err != nil {
		return Config{}, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	cfg := Default()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return Config{}, fmt.Errorf("config must be exactly one YAML document, but contains multiple documents")
	} else if err != io.EOF {
		return Config{}, fmt.Errorf("config has a malformed trailing YAML document: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// rejectDuplicateYAMLKeys walks the YAML node tree and refuses duplicate
// keys at any mapping level, which the decoder itself does not check.
func rejectDuplicateYAMLKeys(data []byte) error {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return err
	}
	return checkDuplicateKeysInNode(&node)
}

func checkDuplicateKeysInNode(node *yaml.Node) error {
	switch node.Kind {
	case yaml.MappingNode:
		seen := map[string]int{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			if first, dup := seen[key]; dup {
				return fmt.Errorf("duplicate key %q at line %d (first seen at line %d); keys must be unique", key, node.Content[i].Line, first)
			}
			seen[key] = node.Content[i].Line
			if err := checkDuplicateKeysInNode(node.Content[i+1]); err != nil {
				return err
			}
		}
	case yaml.SequenceNode, yaml.DocumentNode:
		for _, child := range node.Content {
			if err := checkDuplicateKeysInNode(child); err != nil {
				return err
			}
		}
	}
	return nil
}
