package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/profile"
)

func registerListProfiles(s *Server, client ControlPlaneClient) {
	s.RegisterTool(Tool{
		Name:        "list_profiles",
		Description: "List configured and explicit repo-local workspace profiles with trust status and role topologies.",
		InputSchema: ToolSchema{
			Type: "object",
			Properties: map[string]PropertyDef{
				"workspace": {
					Type:        "string",
					Description: "Optional workspace path to inspect for repo-local profiles",
				},
			},
		},
		Annotations: &ToolAnnotation{ReadOnly: true},
	}, func(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
		pc, ok := client.(app.ProfileClient)
		if !ok {
			return NewErrorResult("profile operations are not supported by this daemon"), nil
		}
		var input struct {
			Workspace string `json:"workspace"`
		}
		if len(args) > 0 {
			_ = json.Unmarshal(args, &input)
		}
		var wsPaths []string
		if strings.TrimSpace(input.Workspace) != "" {
			wsPaths = []string{strings.TrimSpace(input.Workspace)}
		}
		res, err := pc.Profiles(ctx, app.ProfilesRequest{WorkspacePaths: wsPaths})
		if err != nil {
			return NewErrorResult(fmt.Sprintf("failed to list profiles: %v", err)), nil
		}
		return NewJSONResult(res.Profiles)
	})
}

func registerPreviewProfile(s *Server, client ControlPlaneClient) {
	s.RegisterTool(Tool{
		Name:        "preview_profile",
		Description: "Run preflight validation and preview a workspace profile launch plan (dry-run) without starting sessions.",
		InputSchema: ToolSchema{
			Type: "object",
			Properties: map[string]PropertyDef{
				"name": {
					Type:        "string",
					Description: "Configured or trusted repo-local profile name",
				},
				"workspace": {
					Type:        "string",
					Description: "Optional workspace path to inspect for repo-local profiles",
				},
			},
			Required: []string{"name"},
		},
		Annotations: &ToolAnnotation{ReadOnly: true},
	}, func(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
		pc, ok := client.(app.ProfileClient)
		if !ok {
			return NewErrorResult("profile operations are not supported by this daemon"), nil
		}
		var input struct {
			Name      string `json:"name"`
			Workspace string `json:"workspace"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return NewErrorResult(fmt.Sprintf("invalid arguments: %v", err)), nil
		}
		if strings.TrimSpace(input.Name) == "" {
			return NewErrorResult("name is required"), nil
		}
		var wsPaths []string
		if strings.TrimSpace(input.Workspace) != "" {
			wsPaths = []string{strings.TrimSpace(input.Workspace)}
		}
		res, err := pc.StartProfile(ctx, app.StartProfileRequest{
			Name:           input.Name,
			DryRun:         true,
			WorkspacePaths: wsPaths,
		})
		if err != nil {
			return NewErrorResult(fmt.Sprintf("failed to preview profile: %v", err)), nil
		}
		return NewJSONResult(res.Result)
	})
}

func registerStartProfile(s *Server, client ControlPlaneClient) {
	s.RegisterTool(Tool{
		Name:        "start_profile",
		Description: "Launch a trusted workspace profile topology via the daemon application service, bounded by workspace and agent allowlists.",
		InputSchema: ToolSchema{
			Type: "object",
			Properties: map[string]PropertyDef{
				"name": {
					Type:        "string",
					Description: "Profile name to start",
				},
				"workspace": {
					Type:        "string",
					Description: "Optional workspace path to inspect for repo-local profiles",
				},
				"request_id": {
					Type:        "string",
					Description: "Optional idempotency token to prevent duplicate launches upon retry",
				},
			},
			Required: []string{"name"},
		},
		Annotations: &ToolAnnotation{
			ReadOnly:    false,
			Destructive: true,
		},
	}, func(ctx context.Context, args json.RawMessage) (CallToolResult, error) {
		pc, ok := client.(app.ProfileClient)
		if !ok {
			return NewErrorResult("profile operations are not supported by this daemon"), nil
		}
		var input struct {
			Name      string `json:"name"`
			Workspace string `json:"workspace"`
			RequestID string `json:"request_id"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return NewErrorResult(fmt.Sprintf("invalid arguments: %v", err)), nil
		}
		if strings.TrimSpace(input.Name) == "" {
			return NewErrorResult("name is required"), nil
		}

		if input.RequestID != "" && s.Idempotency() != nil {
			if cached, found := s.Idempotency().Get("start_profile:" + input.RequestID); found {
				return cached, nil
			}
		}

		var wsPaths []string
		if strings.TrimSpace(input.Workspace) != "" {
			wsPaths = []string{strings.TrimSpace(input.Workspace)}
		}

		// Preflight check: verify trust, workspace allowlist, and agent allowlist.
		profs, err := pc.Profiles(ctx, app.ProfilesRequest{WorkspacePaths: wsPaths})
		if err != nil {
			return NewErrorResult(fmt.Sprintf("failed to resolve profiles: %v", err)), nil
		}
		var target *profile.Profile
		for i := range profs.Profiles {
			if profs.Profiles[i].Name == input.Name {
				target = &profs.Profiles[i]
				break
			}
		}
		if target == nil {
			return NewErrorResult(fmt.Sprintf("profile %q not found", input.Name)), nil
		}
		if !target.Trusted {
			return NewErrorResult(fmt.Sprintf("approval-required: profile %q is untrusted; AI clients cannot grant repo-local profile trust", input.Name)), nil
		}
		if s.Policy() != nil {
			if err := s.Policy().CheckWorkspaceAllowed(target.CanonicalPath); err != nil {
				return NewErrorResult(err.Error()), nil
			}
			for _, role := range target.Sessions {
				if err := s.Policy().CheckAgentAllowed(string(role.Agent)); err != nil {
					return NewErrorResult(err.Error()), nil
				}
			}
		}

		res, err := pc.StartProfile(ctx, app.StartProfileRequest{
			Name:           input.Name,
			DryRun:         false,
			WorkspacePaths: wsPaths,
		})
		if s.Audit() != nil {
			status := "ok"
			if err != nil {
				status = "error"
			} else if res.Result.PartialFailure {
				status = "partial_failure"
			}
			s.Audit().Log(AuditEvent{
				Timestamp: time.Now().UTC(),
				Tool:      "start_profile",
				SessionID: input.Name,
				RequestID: input.RequestID,
				Status:    status,
			})
		}
		if err != nil {
			return NewErrorResult(fmt.Sprintf("start_profile failed: %v", err)), nil
		}

		toolRes, err := NewJSONResult(res.Result)
		if err == nil && input.RequestID != "" && s.Idempotency() != nil {
			s.Idempotency().Set("start_profile:"+input.RequestID, toolRes)
		}
		return toolRes, err
	})
}
