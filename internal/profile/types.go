package profile

import (
	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
)

// Source identifies where a profile definition originated.
type Source string

const (
	SourceUserConfig Source = "user_config"
	SourceRepoLocal  Source = "repo_local"
)

// Profile is a resolved workspace session topology with trust metadata.
type Profile struct {
	Version       int        `json:"version"`
	Name          string     `json:"name"`
	Path          string     `json:"path"`
	CanonicalPath string     `json:"canonical_path"`
	Source        Source     `json:"source"`
	Trusted       bool       `json:"trusted"`
	Sessions      []RoleSpec `json:"sessions"`
}

// RoleSpec defines one role in a workspace profile.
type RoleSpec struct {
	Role  string   `json:"role"`
	Agent agent.ID `json:"agent"`
	Name  string   `json:"name,omitempty"`
	Args  []string `json:"args,omitempty"`
}

// PlanStatus describes the preflight disposition of a role in a LaunchPlan.
type PlanStatus string

const (
	PlanCreate   PlanStatus = "create"
	PlanExisting PlanStatus = "existing"
	PlanBlocked  PlanStatus = "blocked"
)

// RolePlan is the preflight plan for a single role.
type RolePlan struct {
	Role              string     `json:"role"`
	Agent             agent.ID   `json:"agent"`
	SessionName       string     `json:"session_name"`
	ExistingSessionID string     `json:"existing_session_id,omitempty"`
	Status            PlanStatus `json:"status"`
	Reason            string     `json:"reason,omitempty"`
	IdempotencyKey    string     `json:"idempotency_key"`
}

// LaunchPlan is the reviewed dry-run plan produced by preflight validation.
type LaunchPlan struct {
	ProfileName   string     `json:"profile_name"`
	WorkspacePath string     `json:"workspace_path"`
	Source        Source     `json:"source"`
	Trusted       bool       `json:"trusted"`
	Roles         []RolePlan `json:"roles"`
	Valid         bool       `json:"valid"`
	Issues        []string   `json:"issues,omitempty"`
}

// RoleOutcomeStatus describes the execution result of a single role.
type RoleOutcomeStatus string

const (
	OutcomeStarted  RoleOutcomeStatus = "started"
	OutcomeExisting RoleOutcomeStatus = "existing"
	OutcomeFailed   RoleOutcomeStatus = "failed"
	OutcomeSkipped  RoleOutcomeStatus = "skipped"
)

// RoleOutcome records what happened when launching or skipping one role.
type RoleOutcome struct {
	Role           string            `json:"role"`
	Agent          agent.ID          `json:"agent"`
	SessionID      string            `json:"session_id,omitempty"`
	Status         RoleOutcomeStatus `json:"status"`
	Error          string            `json:"error,omitempty"`
	IdempotencyKey string            `json:"idempotency_key"`
}

// StartResult reports the per-role outcome of starting a workspace profile.
type StartResult struct {
	ProfileName    string        `json:"profile_name"`
	WorkspacePath  string        `json:"workspace_path"`
	DryRun         bool          `json:"dry_run,omitempty"`
	Plan           *LaunchPlan   `json:"plan,omitempty"`
	Roles          []RoleOutcome `json:"roles"`
	PartialFailure bool          `json:"partial_failure"`
}
