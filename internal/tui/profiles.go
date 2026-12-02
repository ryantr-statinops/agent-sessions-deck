package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ryantr-statinops/agent-sessions-deck/internal/app"
)

func (m Model) loadProfilesCmd() tea.Cmd {
	pc, ok := m.client.(app.ProfileClient)
	if !ok {
		return nil
	}
	wsPaths := append([]string(nil), m.recentWorkspaces...)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		res, err := pc.Profiles(ctx, app.ProfilesRequest{WorkspacePaths: wsPaths})
		return profilesLoadedMsg{profiles: res.Profiles, err: err}
	}
}

func (m Model) startProfileCmd(name string, dryRun bool) tea.Cmd {
	pc, ok := m.client.(app.ProfileClient)
	if !ok {
		return nil
	}
	wsPaths := append([]string(nil), m.recentWorkspaces...)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := pc.StartProfile(ctx, app.StartProfileRequest{
			Name:           name,
			DryRun:         dryRun,
			WorkspacePaths: wsPaths,
		})
		return profileStartResultMsg{result: res.Result, err: err}
	}
}

func (m Model) handleProfilesKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.mode = ViewDashboard
		return m, nil
	case "up", "k":
		if m.profileCursor > 0 {
			m.profileCursor--
			m.profilePreview = nil
			m.profileResult = nil
		}
		return m, nil
	case "down", "j":
		if m.profileCursor < len(m.profiles)-1 {
			m.profileCursor++
			m.profilePreview = nil
			m.profileResult = nil
		}
		return m, nil
	case "d":
		if len(m.profiles) > 0 && m.profileCursor < len(m.profiles) {
			return m, m.startProfileCmd(m.profiles[m.profileCursor].Name, true)
		}
		return m, nil
	case "enter", "s":
		if len(m.profiles) > 0 && m.profileCursor < len(m.profiles) {
			return m, m.startProfileCmd(m.profiles[m.profileCursor].Name, false)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) renderProfiles() string {
	theme := NewTheme()
	var b strings.Builder
	b.WriteString(theme.DetailTitle.Render(" Workspace Profiles ") + "\n\n")

	if len(m.profiles) == 0 {
		b.WriteString("  " + theme.KeyDesc.Render("No workspace profiles configured.") + "\n\n")
		b.WriteString(theme.KeyDesc.Render("  [Esc] Back to Dashboard") + "\n")
		return b.String()
	}

	for i, p := range m.profiles {
		trust := "trusted"
		if !p.Trusted {
			trust = "untrusted"
		}
		line := fmt.Sprintf("%-18s %-11s %-9s %d roles  %s",
			p.Name, p.Source, trust, len(p.Sessions), p.CanonicalPath)
		if i == m.profileCursor {
			b.WriteString(theme.SelectedRow.Render("> "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}

	if m.profileResult != nil {
		b.WriteString("\n" + theme.DetailTitle.Render(fmt.Sprintf("Last Action: %s (dry_run=%t, partial_failure=%t)",
			m.profileResult.ProfileName, m.profileResult.DryRun, m.profileResult.PartialFailure)) + "\n")
		for _, r := range m.profileResult.Roles {
			note := r.Error
			if note == "" && r.SessionID != "" {
				note = "session=" + r.SessionID
			}
			b.WriteString(fmt.Sprintf("  - %-14s %-10s [%s] %s\n", r.Role, r.Agent, r.Status, note))
		}
	} else if m.profilePreview != nil {
		b.WriteString("\n" + theme.DetailTitle.Render("Dry-Run Preview:") + "\n")
		for _, r := range m.profilePreview.Roles {
			b.WriteString(fmt.Sprintf("  - %-14s %-10s [%s] %s\n", r.Role, r.Agent, r.Status, r.Reason))
		}
	}

	b.WriteString("\n" + theme.KeyDesc.Render("  [↑/↓] Select  [d] Dry-run preview  [Enter/s] Start profile  [Esc] Back") + "\n")
	return b.String()
}
