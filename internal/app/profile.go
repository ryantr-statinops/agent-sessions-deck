package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
)

// ProfilesRequest queries resolved workspace profiles and optional repo-local
// definitions from explicit workspace paths.
type ProfilesRequest struct {
	WorkspacePaths []string `json:"workspace_paths,omitempty"`
}

// ProfilesResult returns the resolved profiles.
type ProfilesResult struct {
	Profiles []profile.Profile `json:"profiles"`
}

// StartProfileRequest previews (dry-run) or launches a named workspace profile.
type StartProfileRequest struct {
	Name           string   `json:"name"`
	DryRun         bool     `json:"dry_run,omitempty"`
	WorkspacePaths []string `json:"workspace_paths,omitempty"`
}

// StartProfileResult wraps the per-role profile start or dry-run outcome.
type StartProfileResult struct {
	Result profile.StartResult `json:"result"`
}

// TrustProfileRequest explicitly trusts a repo-local profile workspace path.
type TrustProfileRequest struct {
	WorkspacePath string `json:"workspace_path"`
}

// TrustProfileResult reports the canonical path that was trusted.
type TrustProfileResult struct {
	CanonicalPath string `json:"canonical_path"`
}

// ProfileClient defines the application boundary for workspace profiles.
type ProfileClient interface {
	Profiles(ctx context.Context, req ProfilesRequest) (ProfilesResult, error)
	StartProfile(ctx context.Context, req StartProfileRequest) (StartProfileResult, error)
	TrustProfile(ctx context.Context, req TrustProfileRequest) (TrustProfileResult, error)
}

func (s *Service) trustStore() *profile.TrustStore {
	if s.stateDir == "" {
		return nil
	}
	return profile.NewTrustStore(s.stateDir)
}

func (s *Service) knownWorkspacePaths(ctx context.Context, extra []string) []string {
	seen := map[string]bool{}
	var paths []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		paths = append(paths, p)
	}
	for _, p := range extra {
		add(p)
	}
	for _, w := range s.cfg.Workspaces {
		add(w.Path)
	}
	for _, p := range s.cfg.Profiles {
		add(p.Path)
	}
	if list, err := s.List(ctx, ListRequest{}); err == nil {
		for _, r := range list.Snapshot.Sessions {
			add(r.WorkspaceID.String())
		}
	}
	return paths
}

// Profiles resolves all configured and explicit repo-local workspace profiles.
func (s *Service) Profiles(ctx context.Context, req ProfilesRequest) (ProfilesResult, error) {
	wsPaths := s.knownWorkspacePaths(ctx, req.WorkspacePaths)
	profs, err := profile.LoadAll(s.cfg, wsPaths, s.trustStore())
	if err != nil {
		return ProfilesResult{}, session.WrapError(session.CodeInvalidConfiguration, "profile", err.Error(), "fix the profile YAML definition and retry", err)
	}
	return ProfilesResult{Profiles: profs}, nil
}

// StartProfile runs preflight validation (and launches roles when DryRun is false).
func (s *Service) StartProfile(ctx context.Context, req StartProfileRequest) (StartProfileResult, error) {
	if strings.TrimSpace(req.Name) == "" {
		return StartProfileResult{}, session.NewError(session.CodeInvalidConfiguration, "profile", "profile name is required", "pass a configured profile name")
	}
	res, err := s.Profiles(ctx, ProfilesRequest{WorkspacePaths: req.WorkspacePaths})
	if err != nil {
		return StartProfileResult{}, err
	}
	var target *profile.Profile
	for i := range res.Profiles {
		if res.Profiles[i].Name == req.Name {
			target = &res.Profiles[i]
			break
		}
	}
	if target == nil {
		return StartProfileResult{}, session.NewError(session.CodeNotFound, req.Name, fmt.Sprintf("profile %q not found", req.Name), "list available profiles with 'asd workspace profiles'")
	}

	available := map[agent.ID]bool{}
	if scan, err := s.Scan(ctx, ScanRequest{}); err == nil {
		for _, a := range scan.Agents {
			available[a.ID] = a.Launchable
		}
	}

	var snapshots []session.SessionSnapshot
	if list, err := s.List(ctx, ListRequest{}); err == nil {
		snapshots = list.Snapshot.Sessions
	}

	launcher := &serviceProfileLauncher{svc: s}
	startRes, err := profile.StartTopology(ctx, *target, available, snapshots, launcher, profile.StartOptions{DryRun: req.DryRun})
	if err != nil {
		return StartProfileResult{Result: startRes}, session.WrapError(session.CodePermissionDenied, target.Name, err.Error(), "trust the repo-local profile explicitly before starting", err)
	}
	return StartProfileResult{Result: startRes}, nil
}

// TrustProfile explicitly records a workspace path as trusted for repo-local profiles.
func (s *Service) TrustProfile(_ context.Context, req TrustProfileRequest) (TrustProfileResult, error) {
	ts := s.trustStore()
	if ts == nil {
		return TrustProfileResult{}, session.NewError(session.CodeInvalidConfiguration, "profile", "state directory is not configured for persistent profile trust", "add the workspace path to automation.trusted_repo_profiles in config.yaml")
	}
	canon, err := ts.Trust(req.WorkspacePath)
	if err != nil {
		return TrustProfileResult{}, session.WrapError(session.CodeInvalidConfiguration, req.WorkspacePath, err.Error(), "pass an existing workspace directory path", err)
	}
	return TrustProfileResult{CanonicalPath: canon}, nil
}

type serviceProfileLauncher struct {
	svc *Service
}

func (l *serviceProfileLauncher) CreateSession(ctx context.Context, in profile.CreateSessionInput) (string, error) {
	res, err := l.svc.Create(ctx, CreateRequest{
		Agent:         in.Agent,
		WorkspacePath: in.Workspace,
		Name:          in.Name,
		ExtraArgs:     in.Args,
	})
	if err != nil {
		return "", err
	}
	return res.Session.ID.String(), nil
}
