package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/config"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"go.yaml.in/yaml/v3"
)

const RepoProfileRelPath = ".asd/profiles.yaml"

// TrustStore persists canonical workspace paths whose repo-local profiles have
// been explicitly trusted by the user.
type TrustStore struct {
	path string
}

// NewTrustStore creates a TrustStore backed by a JSON file in the state dir.
func NewTrustStore(stateDir string) *TrustStore {
	if stateDir == "" {
		return &TrustStore{}
	}
	return &TrustStore{path: filepath.Join(stateDir, "trusted_profiles.json")}
}

// List returns the sorted list of trusted canonical workspace paths.
func (ts *TrustStore) List() ([]string, error) {
	if ts == nil || ts.path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(ts.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(data, &paths); err != nil {
		return nil, fmt.Errorf("parse trusted profiles %s: %w", ts.path, err)
	}
	sort.Strings(paths)
	return paths, nil
}

// Trust records a canonical workspace path as explicitly trusted.
func (ts *TrustStore) Trust(workspacePath string) (string, error) {
	if ts == nil || ts.path == "" {
		return "", fmt.Errorf("trust store path is not configured")
	}
	canon, err := ResolveCanonicalPath(workspacePath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(canon)
	if err != nil {
		return "", fmt.Errorf("workspace path %q: %w", canon, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace path %q is not a directory", canon)
	}
	existing, err := ts.List()
	if err != nil {
		return "", err
	}
	for _, p := range existing {
		if p == canon {
			return canon, nil
		}
	}
	existing = append(existing, canon)
	sort.Strings(existing)
	if err := os.MkdirAll(filepath.Dir(ts.path), 0o700); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return "", err
	}
	tmp := ts.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, ts.path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return canon, nil
}

// ResolveCanonicalPath expands `~`, converts to an absolute path, and resolves
// symlinks when the path exists.
func ResolveCanonicalPath(raw string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	expanded, err := config.ExpandHome(raw, home)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Clean(abs), nil
		}
		return "", err
	}
	return filepath.Clean(resolved), nil
}

// LoadAll resolves profiles from user config (always trusted) and optionally
// from explicit repo-local workspace paths (untrusted unless explicitly trusted
// in cfg.Automation.TrustedRepoProfiles or TrustStore).
func LoadAll(cfg config.Config, repoWorkspaces []string, trustStore *TrustStore) ([]Profile, error) {
	trustedSet := map[string]bool{}
	for _, p := range cfg.Automation.TrustedRepoProfiles {
		if canon, err := ResolveCanonicalPath(p); err == nil {
			trustedSet[canon] = true
		}
	}
	if trustStore != nil {
		if stored, err := trustStore.List(); err == nil {
			for _, p := range stored {
				if canon, err := ResolveCanonicalPath(p); err == nil {
					trustedSet[canon] = true
				}
			}
		}
	}

	var out []Profile
	seenNames := map[string]bool{}
	for _, p := range cfg.Profiles {
		prof, err := fromConfigProfile(p, SourceUserConfig, true)
		if err != nil {
			return nil, err
		}
		seenNames[prof.Name] = true
		out = append(out, prof)
	}

	seenDirs := map[string]bool{}
	for _, ws := range repoWorkspaces {
		if strings.TrimSpace(ws) == "" {
			continue
		}
		canonDir, err := ResolveCanonicalPath(ws)
		if err != nil || seenDirs[canonDir] {
			continue
		}
		seenDirs[canonDir] = true
		repoFile := filepath.Join(canonDir, RepoProfileRelPath)
		data, err := os.ReadFile(repoFile)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read repo profile %s: %w", repoFile, err)
		}
		repoProfiles, err := parseRepoProfiles(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", repoFile, err)
		}
		isTrusted := trustedSet[canonDir]
		for _, rp := range repoProfiles {
			if rp.Path == "" {
				rp.Path = canonDir
			}
			prof, err := fromConfigProfile(rp, SourceRepoLocal, isTrusted)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", repoFile, err)
			}
			if seenNames[prof.Name] {
				// User config takes precedence over repo-local definitions.
				continue
			}
			seenNames[prof.Name] = true
			out = append(out, prof)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func fromConfigProfile(p config.Profile, src Source, trusted bool) (Profile, error) {
	version := p.Version
	if version == 0 {
		version = 1
	}
	canon, err := ResolveCanonicalPath(p.Path)
	if err != nil {
		return Profile{}, fmt.Errorf("profile %q path %q: %w", p.Name, p.Path, err)
	}
	roles := make([]RoleSpec, 0, len(p.Sessions))
	for _, s := range p.Sessions {
		roles = append(roles, RoleSpec{
			Role:  s.Role,
			Agent: agent.ID(s.Agent),
			Name:  s.Name,
			Args:  append([]string(nil), s.Args...),
		})
	}
	return Profile{
		Version:       version,
		Name:          p.Name,
		Path:          p.Path,
		CanonicalPath: canon,
		Source:        src,
		Trusted:       trusted,
		Sessions:      roles,
	}, nil
}

type repoProfileFile struct {
	Profiles []config.Profile `yaml:"profiles"`
}

func parseRepoProfiles(data []byte) ([]config.Profile, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc repoProfileFile
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return nil, fmt.Errorf("repo profile file must contain a single YAML document")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	// Validate via config.Config validation rules without mutating doc.Profiles[i].Path.
	tmpCfg := config.Default()
	tmpCfg.Profiles = make([]config.Profile, len(doc.Profiles))
	copy(tmpCfg.Profiles, doc.Profiles)
	for i := range tmpCfg.Profiles {
		if tmpCfg.Profiles[i].Path == "" {
			tmpCfg.Profiles[i].Path = "."
		}
	}
	if err := tmpCfg.Validate(); err != nil {
		return nil, err
	}
	return doc.Profiles, nil
}

// RoleSessionName returns the deterministic display name for a profile role.
func RoleSessionName(profileName string, r RoleSpec) string {
	if strings.TrimSpace(r.Name) != "" {
		return strings.TrimSpace(r.Name)
	}
	return fmt.Sprintf("%s/%s", profileName, r.Role)
}

// RoleIdempotencyKey computes the stable idempotency key for a role within a
// profile and canonical workspace path.
func RoleIdempotencyKey(profileName, canonicalWorkspace, role string) string {
	return fmt.Sprintf("profile:%s:ws:%s:role:%s", profileName, canonicalWorkspace, role)
}

// ValidatePreflight checks trust, workspace directory existence, agent
// availability, and existing active sessions to produce a LaunchPlan.
func ValidatePreflight(
	prof Profile,
	availableAgents map[agent.ID]bool,
	existingSessions []session.SessionSnapshot,
) LaunchPlan {
	plan := LaunchPlan{
		ProfileName:   prof.Name,
		WorkspacePath: prof.CanonicalPath,
		Source:        prof.Source,
		Trusted:       prof.Trusted,
		Roles:         make([]RolePlan, 0, len(prof.Sessions)),
		Valid:         true,
	}

	if !prof.Trusted {
		plan.Valid = false
		plan.Issues = append(plan.Issues, fmt.Sprintf("repo-local profile %q in %s is untrusted; run 'asd workspace trust %s' first", prof.Name, prof.CanonicalPath, prof.CanonicalPath))
	}

	info, err := os.Stat(prof.CanonicalPath)
	if err != nil {
		plan.Valid = false
		plan.Issues = append(plan.Issues, fmt.Sprintf("workspace %q is not accessible: %v", prof.CanonicalPath, err))
	} else if !info.IsDir() {
		plan.Valid = false
		plan.Issues = append(plan.Issues, fmt.Sprintf("workspace %q is not a directory", prof.CanonicalPath))
	}

	seenRoles := map[string]bool{}
	for _, r := range prof.Sessions {
		sessName := RoleSessionName(prof.Name, r)
		idemKey := RoleIdempotencyKey(prof.Name, prof.CanonicalPath, r.Role)
		rp := RolePlan{
			Role:           r.Role,
			Agent:          r.Agent,
			SessionName:    sessName,
			IdempotencyKey: idemKey,
		}

		if seenRoles[r.Role] {
			rp.Status = PlanBlocked
			rp.Reason = fmt.Sprintf("duplicate role %q", r.Role)
			plan.Valid = false
			plan.Issues = append(plan.Issues, rp.Reason)
			plan.Roles = append(plan.Roles, rp)
			continue
		}
		seenRoles[r.Role] = true

		if !prof.Trusted {
			rp.Status = PlanBlocked
			rp.Reason = "untrusted repo-local profile"
			plan.Roles = append(plan.Roles, rp)
			continue
		}

		if existingID := findExistingRoleSession(prof.CanonicalPath, sessName, r.Agent, existingSessions); existingID != "" {
			rp.Status = PlanExisting
			rp.ExistingSessionID = existingID
			plan.Roles = append(plan.Roles, rp)
			continue
		}

		if availableAgents != nil && !availableAgents[r.Agent] {
			rp.Status = PlanBlocked
			rp.Reason = fmt.Sprintf("agent %q is unavailable", r.Agent)
			plan.Valid = false
			plan.Issues = append(plan.Issues, rp.Reason)
			plan.Roles = append(plan.Roles, rp)
			continue
		}

		rp.Status = PlanCreate
		plan.Roles = append(plan.Roles, rp)
	}

	return plan
}

func findExistingRoleSession(canonicalWS, sessionName string, ag agent.ID, existing []session.SessionSnapshot) string {
	for _, s := range existing {
		if !s.Lifecycle.Active() {
			continue
		}
		if s.WorkspaceID.String() == canonicalWS && s.Name == sessionName && s.AgentID == ag {
			return s.ID.String()
		}
	}
	return ""
}
