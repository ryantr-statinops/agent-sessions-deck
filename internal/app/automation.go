package app

import (
	"context"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/automation"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
)

// AutomationPauseRequest pauses or resumes the daemon automation engine.
type AutomationPauseRequest struct {
	Paused bool `json:"paused"`
}

// AutomationTriggerRequest dispatches an explicit ASD trigger event to the
// daemon automation engine.
type AutomationTriggerRequest struct {
	Event automation.TriggerEvent `json:"event"`
}

// AutomationTriggerResult returns the bounded outcomes produced by the trigger.
type AutomationTriggerResult struct {
	Outcomes []automation.Outcome `json:"outcomes"`
}

// AutomationClient defines the application boundary for daemon automation controls.
type AutomationClient interface {
	AutomationStatus(ctx context.Context) (automation.StatusReport, error)
	AutomationPause(ctx context.Context, req AutomationPauseRequest) (automation.StatusReport, error)
	TriggerAutomation(ctx context.Context, req AutomationTriggerRequest) (AutomationTriggerResult, error)
}

// SetAutomationEngine attaches a daemon-hosted automation engine to Service.
func (s *Service) SetAutomationEngine(eng *automation.Engine) {
	s.mutMu.Lock()
	defer s.mutMu.Unlock()
	s.automation = eng
}

// NewAutomationStarter adapts *Service into an automation.ProfileStarter.
func (s *Service) NewAutomationStarter() automation.ProfileStarter {
	return &serviceAutomationStarter{svc: s}
}

type serviceAutomationStarter struct {
	svc *Service
}

func (a *serviceAutomationStarter) StartProfile(ctx context.Context, name string, dryRun bool) (profile.StartResult, error) {
	res, err := a.svc.StartProfile(ctx, StartProfileRequest{Name: name, DryRun: dryRun})
	return res.Result, err
}

// AutomationStatus returns the automation engine status (or a disabled report).
func (s *Service) AutomationStatus(_ context.Context) (automation.StatusReport, error) {
	if s.automation == nil {
		return automation.StatusReport{Enabled: false}, nil
	}
	return s.automation.Status(), nil
}

// AutomationPause pauses or resumes automation triggers without killing running sessions.
func (s *Service) AutomationPause(_ context.Context, req AutomationPauseRequest) (automation.StatusReport, error) {
	if s.automation == nil {
		return automation.StatusReport{}, session.NewError(session.CodeInvalidConfiguration, "automation", "automation engine is only available inside agentd", "start agentd to manage automation")
	}
	if err := s.automation.SetPaused(req.Paused); err != nil {
		return automation.StatusReport{}, err
	}
	return s.automation.Status(), nil
}

// TriggerAutomation evaluates an explicit ASD trigger event in the daemon engine.
func (s *Service) TriggerAutomation(ctx context.Context, req AutomationTriggerRequest) (AutomationTriggerResult, error) {
	if s.automation == nil {
		return AutomationTriggerResult{}, session.NewError(session.CodeInvalidConfiguration, "automation", "automation engine is only available inside agentd", "start agentd to trigger automation")
	}
	ev := req.Event
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if ev.ID == "" {
		if id, err := s.ids.MintID(ctx); err == nil {
			ev.ID = string(id)
		}
	}
	outcomes := s.automation.HandleEvent(ctx, ev)
	return AutomationTriggerResult{Outcomes: outcomes}, nil
}
