package automation

import "time"

// TriggerType identifies the small set of explicit opt-in ASD triggers.
type TriggerType string

const (
	TriggerWorkspaceOpened  TriggerType = "workspace.opened"
	TriggerProfileRequested TriggerType = "profile.requested"
)

// TriggerEvent is an explicit ASD event evaluated by the automation engine.
type TriggerEvent struct {
	ID              string      `json:"id"`
	Type            TriggerType `json:"type"`
	WorkspacePath   string      `json:"workspace_path,omitempty"`
	ProfileName     string      `json:"profile_name,omitempty"`
	SourceEventType string      `json:"source_event_type,omitempty"`
	Revision        uint64      `json:"revision,omitempty"`
	At              time.Time   `json:"at"`
}

// OutcomeStatus describes the bounded result of evaluating a trigger rule.
type OutcomeStatus string

const (
	OutcomeSuggested OutcomeStatus = "suggested"
	OutcomeStarted   OutcomeStatus = "started"
	OutcomeDeduped   OutcomeStatus = "deduped"
	OutcomeCooldown  OutcomeStatus = "cooldown"
	OutcomeCapped    OutcomeStatus = "capped"
	OutcomePaused    OutcomeStatus = "paused"
	OutcomeDisabled  OutcomeStatus = "disabled"
	OutcomeBlocked   OutcomeStatus = "blocked"
	OutcomeFailed    OutcomeStatus = "failed"
)

// Outcome is a bounded audit record of an automation evaluation.
type Outcome struct {
	EventID string        `json:"event_id"`
	RuleID  string        `json:"rule_id,omitempty"`
	Profile string        `json:"profile,omitempty"`
	Mode    string        `json:"mode,omitempty"`
	Status  OutcomeStatus `json:"status"`
	Reason  string        `json:"reason,omitempty"`
	At      time.Time     `json:"at"`
}

// StatusReport summarizes the current automation engine state.
type StatusReport struct {
	Enabled        bool      `json:"enabled"`
	Paused         bool      `json:"paused"`
	ActiveLaunches int       `json:"active_launches"`
	LastRevision   uint64    `json:"last_revision"`
	ProcessedCount int       `json:"processed_count"`
	RecentOutcomes []Outcome `json:"recent_outcomes,omitempty"`
}
