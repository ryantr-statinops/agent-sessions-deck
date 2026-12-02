package automation

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

const maxRecentOutcomes = 100

// ProfileStarter launches or previews a named workspace profile.
type ProfileStarter interface {
	StartProfile(ctx context.Context, name string, dryRun bool) (profile.StartResult, error)
}

// Engine evaluates opt-in workspace profile triggers inside the daemon with
// event-ID deduplication, cooldowns, concurrency caps, and self-trigger loop guards.
type Engine struct {
	mu      sync.Mutex
	cfg     config.Automation
	starter ProfileStarter
	store   *CheckpointStore
	now     func() time.Time

	cp             Checkpoint
	seenEvents     map[string]bool
	activeLaunches int
	outcomes       []Outcome
}

// NewEngine initializes an automation Engine and loads any persisted checkpoint.
func NewEngine(cfg config.Automation, starter ProfileStarter, store *CheckpointStore) (*Engine, error) {
	cp := Checkpoint{LastFiredByRule: map[string]time.Time{}}
	if store != nil {
		loaded, err := store.Load()
		if err != nil {
			return nil, fmt.Errorf("load automation checkpoint: %w", err)
		}
		cp = loaded
	}
	seen := make(map[string]bool, len(cp.ProcessedEventIDs))
	for _, id := range cp.ProcessedEventIDs {
		seen[id] = true
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 1
	}
	return &Engine{
		cfg:        cfg,
		starter:    starter,
		store:      store,
		now:        time.Now,
		cp:         cp,
		seenEvents: seen,
	}, nil
}

// SetPaused pauses or resumes automation triggers without affecting running sessions.
func (e *Engine) SetPaused(paused bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cp.Paused = paused
	if e.store != nil {
		return e.store.Save(e.cp)
	}
	return nil
}

// Status returns a snapshot of the automation engine state and bounded outcomes.
func (e *Engine) Status() StatusReport {
	e.mu.Lock()
	defer e.mu.Unlock()
	outcomesCopy := make([]Outcome, len(e.outcomes))
	copy(outcomesCopy, e.outcomes)
	return StatusReport{
		Enabled:        e.cfg.Enabled,
		Paused:         e.cp.Paused,
		ActiveLaunches: e.activeLaunches,
		LastRevision:   e.cp.LastRevision,
		ProcessedCount: len(e.cp.ProcessedEventIDs),
		RecentOutcomes: outcomesCopy,
	}
}

// HandleEvent evaluates an explicit ASD trigger event against opt-in rules.
func (e *Engine) HandleEvent(ctx context.Context, ev TriggerEvent) []Outcome {
	if ev.At.IsZero() {
		ev.At = e.now()
	}

	// Self-trigger loop guard: never react to session lifecycle events.
	if strings.HasPrefix(ev.SourceEventType, "session.") {
		return nil
	}
	if ev.Type != TriggerWorkspaceOpened && ev.Type != TriggerProfileRequested {
		return nil
	}

	e.mu.Lock()
	if !e.cfg.Enabled {
		out := Outcome{EventID: ev.ID, Status: OutcomeDisabled, Reason: "automation is disabled", At: ev.At}
		e.recordOutcomeLocked(out)
		e.mu.Unlock()
		return []Outcome{out}
	}
	if e.cp.Paused {
		out := Outcome{EventID: ev.ID, Status: OutcomePaused, Reason: "automation is paused", At: ev.At}
		e.recordOutcomeLocked(out)
		e.mu.Unlock()
		return []Outcome{out}
	}
	if ev.ID != "" && e.seenEvents[ev.ID] {
		out := Outcome{EventID: ev.ID, Status: OutcomeDeduped, Reason: "duplicate event ID", At: ev.At}
		e.recordOutcomeLocked(out)
		e.mu.Unlock()
		return []Outcome{out}
	}

	if ev.ID != "" {
		e.seenEvents[ev.ID] = true
		e.cp.ProcessedEventIDs = append(e.cp.ProcessedEventIDs, ev.ID)
	}
	if ev.Revision > e.cp.LastRevision {
		e.cp.LastRevision = ev.Revision
	}

	cooldown, _ := e.cfg.CooldownDuration()
	if cooldown == 0 {
		cooldown = 30 * time.Second
	}

	type pendingRun struct {
		rule config.AutomationRule
		mode string
	}
	var toRun []pendingRun
	var outcomes []Outcome

	for _, rule := range e.cfg.Rules {
		if !rule.Enabled || TriggerType(rule.Trigger) != ev.Type {
			continue
		}
		if ev.Type == TriggerProfileRequested && ev.ProfileName != "" && rule.Profile != ev.ProfileName {
			continue
		}
		mode := rule.Mode
		if mode == "" {
			mode = "suggest"
		}

		if last, ok := e.cp.LastFiredByRule[rule.ID]; ok && ev.At.Sub(last) < cooldown {
			out := Outcome{EventID: ev.ID, RuleID: rule.ID, Profile: rule.Profile, Mode: mode, Status: OutcomeCooldown, Reason: "cooldown active", At: ev.At}
			e.recordOutcomeLocked(out)
			outcomes = append(outcomes, out)
			continue
		}

		if mode == "suggest" {
			e.cp.LastFiredByRule[rule.ID] = ev.At
			out := Outcome{EventID: ev.ID, RuleID: rule.ID, Profile: rule.Profile, Mode: mode, Status: OutcomeSuggested, Reason: "profile ready to start", At: ev.At}
			e.recordOutcomeLocked(out)
			outcomes = append(outcomes, out)
			continue
		}

		if e.activeLaunches >= e.cfg.MaxConcurrent {
			out := Outcome{EventID: ev.ID, RuleID: rule.ID, Profile: rule.Profile, Mode: mode, Status: OutcomeCapped, Reason: "concurrency cap reached", At: ev.At}
			e.recordOutcomeLocked(out)
			outcomes = append(outcomes, out)
			continue
		}

		e.activeLaunches++
		toRun = append(toRun, pendingRun{rule: rule, mode: mode})
	}

	if e.store != nil {
		_ = e.store.Save(e.cp)
	}
	e.mu.Unlock()

	for _, item := range toRun {
		var out Outcome
		if e.starter == nil {
			out = Outcome{EventID: ev.ID, RuleID: item.rule.ID, Profile: item.rule.Profile, Mode: item.mode, Status: OutcomeFailed, Reason: "profile starter unavailable", At: e.now()}
		} else {
			res, err := e.starter.StartProfile(ctx, item.rule.Profile, false)
			if err != nil {
				out = Outcome{EventID: ev.ID, RuleID: item.rule.ID, Profile: item.rule.Profile, Mode: item.mode, Status: OutcomeBlocked, Reason: err.Error(), At: e.now()}
			} else if res.PartialFailure {
				out = Outcome{EventID: ev.ID, RuleID: item.rule.ID, Profile: item.rule.Profile, Mode: item.mode, Status: OutcomeFailed, Reason: "partial failure launching profile", At: e.now()}
			} else {
				out = Outcome{EventID: ev.ID, RuleID: item.rule.ID, Profile: item.rule.Profile, Mode: item.mode, Status: OutcomeStarted, At: e.now()}
			}
		}

		e.mu.Lock()
		e.activeLaunches--
		if out.Status == OutcomeStarted {
			e.cp.LastFiredByRule[item.rule.ID] = ev.At
			if e.store != nil {
				_ = e.store.Save(e.cp)
			}
		}
		e.recordOutcomeLocked(out)
		e.mu.Unlock()
		outcomes = append(outcomes, out)
	}

	return outcomes
}

func (e *Engine) recordOutcomeLocked(out Outcome) {
	// Avoid spamming identical consecutive disabled/paused/cooldown statuses for the same rule.
	if n := len(e.outcomes); n > 0 {
		last := e.outcomes[n-1]
		if last.RuleID == out.RuleID && last.Status == out.Status &&
			(out.Status == OutcomeDisabled || out.Status == OutcomePaused || out.Status == OutcomeCooldown) {
			return
		}
	}
	e.outcomes = append(e.outcomes, out)
	if len(e.outcomes) > maxRecentOutcomes {
		e.outcomes = e.outcomes[len(e.outcomes)-maxRecentOutcomes:]
	}
}
