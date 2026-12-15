package ui

import (
	"strings"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestNewSessionAgentPickerUsesNamedAccountsAndDefaults(t *testing.T) {
	d := NewNewDialog()
	d.presetCommands = []string{"claude", "codex", ""}
	d.SetDefaultTool("claude")
	d.SetSize(80, 24)
	path := t.TempDir()
	d.ShowInGroup("phd", "phd", path, nil, "")
	d.enterAdvances = true
	d.commandInput.SetValue("stale-command")
	cfg := &session.UserConfig{
		Profiles: map[string]session.ProfileSettings{
			"general": {Claude: session.ProfileClaudeSettings{ConfigDir: "~/.claude"}},
			"nulp":    {Claude: session.ProfileClaudeSettings{ConfigDir: "~/.claude-lpnu"}},
		},
		UI: session.UISettings{NewSessionClaudeLabels: map[string]string{"nulp": "claude-lpnu"}},
	}
	d.enableAgentPicker(cfg)

	view := stripAnsi(d.View())
	if !strings.Contains(view, "Name:") || !d.shouldHandleEnterLocally() {
		t.Fatal("the compact dialog must ask for a name before choosing the agent")
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Review notes")})
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	view = stripAnsi(d.View())
	for _, label := range []string{"in group: phd", "claude-general", "claude-lpnu", "codex", "shell"} {
		if !strings.Contains(view, label) {
			t.Fatalf("picker did not show %q", label)
		}
	}
	if strings.Index(view, "codex") > strings.Index(view, "claude-general") {
		t.Fatal("Codex must be shown first")
	}
	for _, label := range []string{"Path:", "Model ID:", "Reasoning effort", "More options", "YOLO"} {
		if strings.Contains(view, label) {
			t.Fatalf("picker showed a hidden field: %s", label)
		}
	}
	if d.GetClaudeAccount() != "general" || d.shouldHandleEnterLocally() {
		t.Fatal("Enter must create with the selected general account")
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if d.GetSelectedCommand() != "codex" || d.GetClaudeAccount() != "" {
		t.Fatal("Codex must come before the Claude accounts without inheriting their slot")
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRight})
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRight})
	if d.GetClaudeAccount() != "nulp" {
		t.Fatal("the second Claude choice must select the existing nulp slot")
	}
	name, gotPath, tool := d.GetValues()
	if name != "Review notes" || gotPath != path || tool != "claude" {
		t.Fatalf("picker returned %q, %q, %q", name, gotPath, tool)
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRight})
	_, _, command := d.GetValues()
	if command != "" {
		t.Fatal("the shell choice must not launch a command left in the full form")
	}
	d.ShowInGroup("main", "main", path, nil, "")
	if d.agentPickerActive() || !strings.Contains(stripAnsi(d.View()), "Path:") {
		t.Fatal("the picker must not carry over to a full form")
	}
}

func TestNewSessionAgentPickerDefaultsToGroupName(t *testing.T) {
	d := NewNewDialog()
	d.presetCommands = []string{"codex", ""}
	d.SetSize(80, 24)
	d.ShowInGroup("work/main", "main", t.TempDir(), nil, "")
	d.titleTaken = func(title string) bool { return title == "main" }
	d.enableAgentPicker(&session.UserConfig{})

	if view := stripAnsi(d.View()); !strings.Contains(view, "main-2") || strings.Contains(view, "codex") {
		t.Fatalf("the name step should preview the available group title: %q", view)
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeySpace})
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if name, _, _ := d.GetValues(); name != "" || d.DerivedName() != "main-2" || d.shouldHandleEnterLocally() {
		t.Fatal("a blank name should advance to the agent picker with the group default")
	}
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if !d.shouldHandleEnterLocally() {
		t.Fatal("Shift+Tab should return to the name field")
	}
}
