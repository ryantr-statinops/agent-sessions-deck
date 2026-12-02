//go:build linux

package cli

import (
	"fmt"

	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/automation"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/session"
	"github.com/spf13/cobra"
)

func automationCommand(opts Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "automation",
		Short: "Inspect and control opt-in daemon automation triggers",
	}
	cmd.AddCommand(
		automationStatusCommand(opts),
		automationPauseCommand(opts, true),
		automationPauseCommand(opts, false),
		automationTriggerCommand(opts),
	)
	return cmd
}

func automationStatusCommand(opts Options) *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show daemon automation status and recent bounded outcomes",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := ownerClient(cmd.Context(), opts)
			if err != nil {
				return err
			}
			ac, ok := client.(app.AutomationClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "automation", "automation operations are not supported by this owner", "update asd/agentd")
			}
			st, err := ac.AutomationStatus(cmd.Context())
			if err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(opts.Stdout, st)
			}
			fmt.Fprintf(opts.Stdout, "enabled=%t paused=%t active_launches=%d processed=%d last_revision=%d\n",
				st.Enabled, st.Paused, st.ActiveLaunches, st.ProcessedCount, st.LastRevision)
			for _, o := range st.RecentOutcomes {
				fmt.Fprintf(opts.Stdout, "  %s rule=%s profile=%s status=%s %s\n",
					o.EventID, o.RuleID, o.Profile, o.Status, o.Reason)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	return cmd
}

func automationPauseCommand(opts Options, pause bool) *cobra.Command {
	var jsonOutput bool
	use := "pause"
	short := "Pause opt-in automation triggers without stopping running sessions"
	if !pause {
		use = "resume"
		short = "Resume opt-in automation triggers"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := ownerClient(cmd.Context(), opts)
			if err != nil {
				return err
			}
			ac, ok := client.(app.AutomationClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "automation", "automation operations are not supported by this owner", "update asd/agentd")
			}
			st, err := ac.AutomationPause(cmd.Context(), app.AutomationPauseRequest{Paused: pause})
			if err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(opts.Stdout, st)
			}
			fmt.Fprintf(opts.Stdout, "automation paused=%t\n", st.Paused)
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	return cmd
}

func automationTriggerCommand(opts Options) *cobra.Command {
	var jsonOutput bool
	var triggerType, wsPath, profileName, eventID string

	cmd := &cobra.Command{
		Use:   "trigger",
		Short: "Dispatch an explicit ASD trigger event to the daemon automation engine",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := ownerClient(cmd.Context(), opts)
			if err != nil {
				return err
			}
			ac, ok := client.(app.AutomationClient)
			if !ok {
				return session.NewError(session.CodeInvalidConfiguration, "automation", "automation operations are not supported by this owner", "update asd/agentd")
			}
			res, err := ac.TriggerAutomation(cmd.Context(), app.AutomationTriggerRequest{
				Event: automation.TriggerEvent{
					ID:            eventID,
					Type:          automation.TriggerType(triggerType),
					WorkspacePath: wsPath,
					ProfileName:   profileName,
				},
			})
			if err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(opts.Stdout, res)
			}
			for _, o := range res.Outcomes {
				fmt.Fprintf(opts.Stdout, "rule=%s profile=%s status=%s %s\n", o.RuleID, o.Profile, o.Status, o.Reason)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "write stable JSON to stdout")
	cmd.Flags().StringVar(&triggerType, "type", string(automation.TriggerWorkspaceOpened), "trigger type (workspace.opened or profile.requested)")
	cmd.Flags().StringVar(&wsPath, "workspace", "", "workspace path for the trigger")
	cmd.Flags().StringVar(&profileName, "profile", "", "profile name for profile.requested trigger")
	cmd.Flags().StringVar(&eventID, "event-id", "", "optional explicit event ID for idempotency")
	return cmd
}
