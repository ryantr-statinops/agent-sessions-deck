//go:build linux

package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/agent"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/workspace"
	"github.com/spf13/cobra"
)

func workspaceCommand(opts Options) *cobra.Command {
	var jsonOutput bool
	var lifecycle, agentID string

	cmd := &cobra.Command{
		Use:     "workspace",
		Aliases: []string{"workspaces"},
		Short:   "List and inspect session workspaces",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWorkspaceList(cmd, opts, jsonOutput, lifecycle, agentID)
		},
	}

	listCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List workspaces with session summaries",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWorkspaceList(cmd, opts, jsonOutput, lifecycle, agentID)
		},
	}

	for _, c := range []*cobra.Command{cmd, listCmd} {
		c.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
		c.Flags().StringVarP(&lifecycle, "lifecycle", "l", "", "filter by session lifecycle")
		c.Flags().StringVarP(&agentID, "agent", "a", "", "filter by agent ID")
	}

	cmd.AddCommand(listCmd)
	cmd.AddCommand(workspaceProfilesCommand(opts))
	cmd.AddCommand(workspaceStartCommand(opts))
	cmd.AddCommand(workspaceTrustCommand(opts))
	return cmd
}

func runWorkspaceList(cmd *cobra.Command, opts Options, jsonOutput bool, lifecycle, agentID string) error {
	client, err := readClient(cmd.Context(), opts)
	if err != nil {
		return err
	}

	req := app.WorkspacesRequest{
		AgentID: agent.ID(agentID),
	}
	if lifecycle != "" {
		req.Lifecycles = []session.Lifecycle{session.Lifecycle(lifecycle)}
	}

	result, err := client.Workspaces(cmd.Context(), req)
	if err != nil {
		return err
	}

	if jsonOutput {
		return writeJSON(opts.Stdout, workspacesDocumentOf(result))
	}

	if len(result.Workspaces) == 0 {
		fmt.Fprintln(opts.Stdout, "No workspaces found.")
		return nil
	}

	fmt.Fprintln(opts.Stdout, "WORKSPACE\tGIT\tACTIVE\tTOTAL\tSESSIONS")
	for _, ws := range result.Workspaces {
		gitInfo := "-"
		if ws.Git != nil {
			branch := ws.Git.Branch
			if ws.Git.Detached {
				branch = "detached"
			}
			if ws.Git.Dirty {
				branch += "*"
			}
			gitInfo = branch
		}
		pathDisplay := ws.Workspace.Path()
		if workspace.IsSubdirectoryOfGitRoot(ws.Workspace) {
			pathDisplay += " [subdir]"
		}
		sessionList := strings.Join(ws.SessionIDs, ", ")
		if sessionList == "" {
			sessionList = "-"
		}
		fmt.Fprintf(opts.Stdout, "%s\t%s\t%d\t%d\t%s\n",
			pathDisplay, gitInfo, ws.ActiveCount, ws.TotalCount, sessionList)
	}
	return nil
}

func workspaceProfilesCommand(opts Options) *cobra.Command {
	var jsonOutput bool
	var wsPaths []string

	cmd := &cobra.Command{
		Use:   "profiles",
		Short: "List configured and explicit repo-local workspace profiles",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := readClient(cmd.Context(), opts)
			if err != nil {
				return err
			}
			pc, ok := client.(app.ProfileClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "profile", "profile operations are not supported by this client", "update asd/agentd")
			}
			if len(wsPaths) == 0 {
				if cwd, err := os.Getwd(); err == nil {
					wsPaths = []string{cwd}
				}
			}
			res, err := pc.Profiles(cmd.Context(), app.ProfilesRequest{WorkspacePaths: wsPaths})
			if err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(opts.Stdout, res)
			}
			if len(res.Profiles) == 0 {
				fmt.Fprintln(opts.Stdout, "No workspace profiles found.")
				return nil
			}
			fmt.Fprintln(opts.Stdout, "NAME\tSOURCE\tTRUSTED\tROLES\tWORKSPACE")
			for _, p := range res.Profiles {
				fmt.Fprintf(opts.Stdout, "%s\t%s\t%t\t%d\t%s\n",
					p.Name, p.Source, p.Trusted, len(p.Sessions), p.CanonicalPath)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	cmd.Flags().StringSliceVar(&wsPaths, "workspace", nil, "explicit workspace paths to inspect for repo-local profiles")
	return cmd
}

func workspaceStartCommand(opts Options) *cobra.Command {
	var dryRun, jsonOutput bool
	var wsPaths []string

	cmd := &cobra.Command{
		Use:   "start <profile-name>",
		Short: "Start or dry-run a workspace profile topology",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var client app.Client
			var err error
			if dryRun {
				client, err = readClient(cmd.Context(), opts)
			} else {
				client, err = ownerClient(cmd.Context(), opts)
			}
			if err != nil {
				return err
			}
			pc, ok := client.(app.ProfileClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "profile", "profile operations are not supported by this owner", "update asd/agentd")
			}
			if len(wsPaths) == 0 {
				if cwd, err := os.Getwd(); err == nil {
					wsPaths = []string{cwd}
				}
			}
			res, err := pc.StartProfile(cmd.Context(), app.StartProfileRequest{
				Name:           args[0],
				DryRun:         dryRun,
				WorkspacePaths: wsPaths,
			})
			if err != nil {
				return err
			}
			if jsonOutput {
				if err := writeJSON(opts.Stdout, res); err != nil {
					return err
				}
			} else {
				mode := "START"
				if res.Result.DryRun {
					mode = "DRY-RUN"
				}
				fmt.Fprintf(opts.Stdout, "[%s] profile=%s workspace=%s\n", mode, res.Result.ProfileName, res.Result.WorkspacePath)
				fmt.Fprintln(opts.Stdout, "ROLE\tAGENT\tSTATUS\tSESSION\tNOTE")
				for _, r := range res.Result.Roles {
					sid := r.SessionID
					if sid == "" {
						sid = "-"
					}
					note := r.Error
					if note == "" {
						note = "-"
					}
					fmt.Fprintf(opts.Stdout, "%s\t%s\t%s\t%s\t%s\n",
						r.Role, r.Agent, r.Status, sid, note)
				}
			}
			if res.Result.PartialFailure {
				return session.NewError(session.CodeConflict, args[0], "one or more profile roles failed to start", "review failed roles and rerun 'asd workspace start "+args[0]+"'")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate and print the launch plan without starting sessions")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	cmd.Flags().StringSliceVar(&wsPaths, "workspace", nil, "explicit workspace paths to inspect for repo-local profiles")
	return cmd
}

func workspaceTrustCommand(opts Options) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   "trust [workspace-path]",
		Short: "Explicitly trust a workspace directory for repo-local profiles",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := "."
			if len(args) == 1 {
				target = args[0]
			}
			client, err := readClient(cmd.Context(), opts)
			if err != nil {
				return err
			}
			pc, ok := client.(app.ProfileClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "profile", "profile operations are not supported by this client", "update asd/agentd")
			}
			res, err := pc.TrustProfile(cmd.Context(), app.TrustProfileRequest{WorkspacePath: target})
			if err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(opts.Stdout, res)
			}
			fmt.Fprintf(opts.Stdout, "Trusted repo-local profiles for %s\n", res.CanonicalPath)
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	return cmd
}

// ensure context import is used even if signatures change
var _ = context.Background
