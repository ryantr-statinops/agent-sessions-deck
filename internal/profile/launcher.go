package profile

import (
	"context"
	"fmt"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
)

// CreateSessionInput is the per-role launch request passed to SessionLauncher.
type CreateSessionInput struct {
	Agent          agent.ID
	Workspace      string
	Name           string
	Args           []string
	IdempotencyKey string
}

// SessionLauncher abstracts session creation so profile orchestration remains
// decoupled from application-service internals.
type SessionLauncher interface {
	CreateSession(ctx context.Context, in CreateSessionInput) (sessionID string, err error)
}

// StartOptions controls dry-run vs execution behavior of StartTopology.
type StartOptions struct {
	DryRun bool
}

// StartTopology evaluates preflight checks and launches missing profile roles
// idempotently without killing previously succeeded roles on partial failure.
func StartTopology(
	ctx context.Context,
	prof Profile,
	availableAgents map[agent.ID]bool,
	existingSessions []session.SessionSnapshot,
	launcher SessionLauncher,
	opts StartOptions,
) (StartResult, error) {
	plan := ValidatePreflight(prof, availableAgents, existingSessions)
	res := StartResult{
		ProfileName:   prof.Name,
		WorkspacePath: prof.CanonicalPath,
		DryRun:        opts.DryRun,
		Plan:          &plan,
		Roles:         make([]RoleOutcome, 0, len(plan.Roles)),
	}

	if opts.DryRun {
		for _, rp := range plan.Roles {
			status := OutcomeSkipped
			if rp.Status == PlanExisting {
				status = OutcomeExisting
			}
			res.Roles = append(res.Roles, RoleOutcome{
				Role:           rp.Role,
				Agent:          rp.Agent,
				SessionID:      rp.ExistingSessionID,
				Status:         status,
				Error:          rp.Reason,
				IdempotencyKey: rp.IdempotencyKey,
			})
		}
		return res, nil
	}

	if !prof.Trusted {
		return res, fmt.Errorf("profile %q in %s is untrusted; trust it explicitly before launching", prof.Name, prof.CanonicalPath)
	}
	if launcher == nil {
		return res, fmt.Errorf("session launcher is required")
	}

	roleArgs := make(map[string][]string, len(prof.Sessions))
	for _, s := range prof.Sessions {
		roleArgs[s.Role] = s.Args
	}

	for _, rp := range plan.Roles {
		switch rp.Status {
		case PlanExisting:
			res.Roles = append(res.Roles, RoleOutcome{
				Role:           rp.Role,
				Agent:          rp.Agent,
				SessionID:      rp.ExistingSessionID,
				Status:         OutcomeExisting,
				IdempotencyKey: rp.IdempotencyKey,
			})
		case PlanBlocked:
			res.PartialFailure = true
			res.Roles = append(res.Roles, RoleOutcome{
				Role:           rp.Role,
				Agent:          rp.Agent,
				Status:         OutcomeFailed,
				Error:          rp.Reason,
				IdempotencyKey: rp.IdempotencyKey,
			})
		case PlanCreate:
			sid, err := launcher.CreateSession(ctx, CreateSessionInput{
				Agent:          rp.Agent,
				Workspace:      prof.CanonicalPath,
				Name:           rp.SessionName,
				Args:           append([]string(nil), roleArgs[rp.Role]...),
				IdempotencyKey: rp.IdempotencyKey,
			})
			if err != nil {
				res.PartialFailure = true
				res.Roles = append(res.Roles, RoleOutcome{
					Role:           rp.Role,
					Agent:          rp.Agent,
					Status:         OutcomeFailed,
					Error:          err.Error(),
					IdempotencyKey: rp.IdempotencyKey,
				})
				continue
			}
			res.Roles = append(res.Roles, RoleOutcome{
				Role:           rp.Role,
				Agent:          rp.Agent,
				SessionID:      sid,
				Status:         OutcomeStarted,
				IdempotencyKey: rp.IdempotencyKey,
			})
		}
	}

	return res, nil
}
