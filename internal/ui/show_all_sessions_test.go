package ui

import (
	"testing"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestShowAllSessionsKeepsActiveRowsVisible(t *testing.T) {
	writeBadgeConfig(t, "[display]\nshow_all_sessions = true\ndefault_filter = \"idle\"\n")
	home := newTestHomeWithItems(140, 40, nil)
	rows := []*session.Instance{
		{ID: "parent", GroupPath: "main", Status: session.StatusWaiting},
		{ID: "child", GroupPath: "main", ParentSessionID: "parent", Status: session.StatusStopped},
		{ID: "error", GroupPath: "phd", Status: session.StatusError},
		{ID: "archived", GroupPath: "main", Status: session.StatusStopped, ArchivedAt: time.Now()},
	}
	home.instances = rows
	home.groupTree = session.NewGroupTree(rows)
	home.groupTree.CollapseGroup("phd")
	home.parentChildrenCollapsed["parent"] = true
	home.rebuildFlatItems()

	assertActiveRows := func() {
		t.Helper()
		for _, id := range []string{"parent", "child", "error"} {
			if home.flatItemIndexByID(id) < 0 {
				t.Errorf("active row %q is missing", id)
			}
		}
		if home.flatItemIndexByID("archived") >= 0 {
			t.Error("archived row appeared in the active view")
		}
	}
	press := func(key rune) {
		home.handleMainKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	}
	assertActiveRows()
	for _, key := range "!@#%&*" {
		press(key)
		assertActiveRows()
	}
	press('^')
	if home.flatItemIndexByID("archived") < 0 || home.flatItemIndexByID("parent") >= 0 {
		t.Fatal("archive view did not show only archived rows")
	}
	press('^')
	assertActiveRows()

	home.SetGroupScope("main")
	home.rebuildFlatItems()
	for _, id := range []string{"parent", "child"} {
		if home.flatItemIndexByID(id) < 0 {
			t.Errorf("scoped view omitted %q", id)
		}
	}
	if home.flatItemIndexByID("error") >= 0 {
		t.Error("session from another group appeared in scoped All view")
	}
}
