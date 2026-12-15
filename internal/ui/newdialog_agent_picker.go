package ui

import (
	"slices"
	"strings"

	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type newSessionAgentChoice struct {
	label   string
	account string
	preset  int
}

func (d *NewDialog) agentPickerActive() bool {
	return len(d.agentChoices) > 0
}

func (d *NewDialog) enableAgentPicker(cfg *session.UserConfig) {
	accounts := session.ConfiguredAccountNames(cfg)
	defaultAccount := d.GetClaudeAccount()
	labels := toolPillLabels(d.presetCommands)
	d.agentChoices = nil
	d.agentChoiceCursor = 0
	d.commandInput.SetValue("")
	for preset, command := range d.presetCommands {
		if preset == d.commandCursor {
			d.agentChoiceCursor = len(d.agentChoices)
		}
		if command != "claude" || len(accounts) == 0 {
			d.agentChoices = append(d.agentChoices, newSessionAgentChoice{label: labels[preset], preset: preset})
			continue
		}
		for _, account := range accounts {
			label := strings.TrimSpace(cfg.UI.NewSessionClaudeLabels[account])
			if label == "" {
				label = "claude-" + account
			}
			if preset == d.commandCursor && account == defaultAccount {
				d.agentChoiceCursor = len(d.agentChoices)
			}
			d.agentChoices = append(d.agentChoices, newSessionAgentChoice{label: label, account: account, preset: preset})
		}
	}
	d.SetClaudeHooksUndecided(false)
	if d.agentPickerActive() {
		selected := d.agentChoices[d.agentChoiceCursor]
		codex := slices.IndexFunc(d.agentChoices, func(choice newSessionAgentChoice) bool {
			return d.presetCommands[choice.preset] == "codex"
		})
		if codex > 0 {
			choice := d.agentChoices[codex]
			copy(d.agentChoices[1:codex+1], d.agentChoices[:codex])
			d.agentChoices[0] = choice
		}
		d.selectAgentChoice(slices.Index(d.agentChoices, selected))
	}
}

func (d *NewDialog) selectAgentChoice(index int) {
	d.agentChoiceCursor = index
	preset := d.agentChoices[index].preset
	if d.commandCursor != preset {
		d.commandCursor = preset
		d.modelInput.SetValue("")
		d.updateToolOptions()
	}
	d.ClearError()
}

func (d *NewDialog) updateAgentPicker(msg tea.Msg) tea.Cmd {
	if d.nameInput.Focused() {
		if key, ok := msg.(tea.KeyMsg); ok && (key.Type == tea.KeyEnter || key.Type == tea.KeyTab) {
			d.nameInput.Blur()
			d.ClearError()
			return nil
		}
		var cmd tea.Cmd
		d.nameInput, cmd = d.nameInput.Update(msg)
		return cmd
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		count := len(d.agentChoices)
		switch key.String() {
		case "shift+tab":
			return d.nameInput.Focus()
		case "left", "up":
			d.selectAgentChoice((d.agentChoiceCursor + count - 1) % count)
		case "right", "down", "tab":
			d.selectAgentChoice((d.agentChoiceCursor + 1) % count)
		}
	}
	return nil
}

func (d *NewDialog) viewAgentPicker() string {
	width := d.effectiveDialogWidth()
	innerWidth := max(1, width-8)
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(ColorCyan).Render("New Session"),
		lipgloss.NewStyle().Foreground(ColorPurple).Render("in group: " + sanitizeMatchForDisplay(d.parentGroupName)),
		"",
	}
	hint := lipgloss.NewStyle().Foreground(ColorComment)
	if d.nameInput.Focused() {
		d.nameInput.Placeholder = sanitizeMatchForDisplay(d.DerivedName())
		lines = append(lines, "Name: "+renderFieldBar(d.nameInput.View(), d.nameInput.Width),
			"", hint.Render("Enter choose agent │ Esc cancel"))
	} else {
		labels := make([]string, len(d.agentChoices))
		missing := make([]bool, len(d.agentChoices))
		for i, choice := range d.agentChoices {
			labels[i] = truncateStr(sanitizeMatchForDisplay(choice.label), max(1, innerWidth-4))
			missing[i] = !d.toolIsInstalled(d.presetCommands[choice.preset])
		}
		name := strings.TrimSpace(d.nameInput.Value())
		if name == "" {
			name = d.DerivedName()
		}
		lines = append(lines, "Name: "+truncateStr(sanitizeMatchForDisplay(name), max(1, innerWidth-6)),
			renderToolPillsMarked(labels, d.agentChoiceCursor, missing, "", innerWidth),
			"", hint.Render("←→ agent │ Enter create │ Shift+Tab edit name │ Esc cancel"))
	}
	if d.validationErr != "" {
		lines = append(lines, lipgloss.NewStyle().Foreground(ColorRed).Render(sanitizeMatchForDisplay(d.validationErr)))
	}
	style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(ColorCyan).
		Background(ColorSurface).Padding(1, 4).Width(width)
	box := renderSurfaceBox(style, strings.Join(lines, "\n"))
	return lipgloss.Place(d.width, d.height, lipgloss.Center, lipgloss.Center, box)
}
