package ui

import (
	"errors"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestSessionCreatedStaysVisibleAfterStatusChanges(t *testing.T) {
	home, _ := buildFocusHome(t)
	home.SetGroupScope("alpha")
	home.timeFilter = session.TimeFilterToday
	home.handleMainKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'#'}})
	if home.statusFilter != session.StatusIdle {
		t.Fatalf("fixture status filter = %q, want Idle", home.statusFilter)
	}

	inst := session.NewInstanceWithTool("new-session", t.TempDir(), "codex")
	inst.GroupPath = "alpha"
	inst.Status = session.StatusStarting
	home.Update(sessionCreatedMsg{instance: inst})
	if selected := home.getSelectedSession(); selected != inst {
		t.Fatal("new session was not selected after creation")
	}

	before := home.captureSelectedItemIdentity()
	inst.ApplyObservedStatus(session.StatusWaiting, false)
	home.rebuildFlatItemsPreservingSelection(before)
	if home.flatItemIndexByID(inst.ID) < 0 {
		t.Fatal("new session disappeared after changing from Starting to Waiting")
	}
	if selected := home.getSelectedSession(); selected != inst {
		t.Fatal("new session lost selection after changing status")
	}
	if home.groupScope != "alpha" || home.timeFilter != session.TimeFilterToday {
		t.Fatalf("creation changed group scope or time filter: %q, %v", home.groupScope, home.timeFilter)
	}
}

func TestSessionCreationFailureKeepsStatusFilter(t *testing.T) {
	home, _ := buildFocusHome(t)
	home.handleMainKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'#'}})
	home.Update(sessionCreatedMsg{err: errors.New("failed to start session")})
	if home.statusFilter != session.StatusIdle {
		t.Fatalf("status filter after failed creation = %q, want Idle", home.statusFilter)
	}
}
