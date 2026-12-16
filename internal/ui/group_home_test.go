package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/asheshgoplani/agent-deck/internal/session"
)

func TestGroupHomeUIDialogCreatesOnlyOnSubmit(t *testing.T) {
	skipIfNoTmuxBinaryUI(t)
	h, groupHome := groupHomeTestModel(t)
	h.openLocalNewSessionDialog()
	if _, path, _ := h.newDialog.GetValues(); path != groupHome {
		t.Fatalf("initial path = %q, want %q", path, groupHome)
	}
	assertGroupHomeAbsent(t, groupHome)
	h.handleNewDialogKey(tea.KeyMsg{Type: tea.KeyEsc})
	assertGroupHomeAbsent(t, groupHome)

	h.openLocalNewSessionDialog()
	h.newDialog.SetDefaultTool("")
	_, cmd := h.handleNewDialogKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	assertGroupHomeAbsent(t, groupHome)
	assertGroupHomeSession(t, cmd, groupHome)
}

func TestGroupHomeUIDialogHonorsEditedRelativePath(t *testing.T) {
	skipIfNoTmuxBinaryUI(t)
	h, groupHome := groupHomeTestModel(t)
	h.openLocalNewSessionDialog()
	h.newDialog.SetDefaultTool("")
	h.newDialog.SetPath(".")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	_, cmd := h.handleNewDialogKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	assertGroupHomeSession(t, cmd, cwd)
	assertGroupHomeAbsent(t, groupHome)
}

func TestGroupHomeUIQuickCreateUsesGroupHome(t *testing.T) {
	skipIfNoTmuxBinaryUI(t)
	h, groupHome := groupHomeTestModel(t)
	cmd := h.quickCreateSession()
	assertGroupHomeAbsent(t, groupHome)
	assertGroupHomeSession(t, cmd, groupHome)

	info, err := os.Stat(groupHome)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("group home mode = %o, want 0700", info.Mode().Perm())
	}
}

func TestGroupHomeUIQuickCreateReportsUnusableHome(t *testing.T) {
	skipIfNoTmuxBinaryUI(t)
	h, groupHome := groupHomeTestModel(t)
	base := filepath.Dir(filepath.Dir(filepath.Dir(groupHome)))
	if err := os.WriteFile(base, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	msg := h.quickCreateSession()().(sessionCreatedMsg)
	if msg.err == nil || msg.instance != nil {
		t.Fatalf("quick create resolved an unusable home: %+v", msg)
	}
}

func groupHomeTestModel(t *testing.T) (*Home, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	configDir := filepath.Join(home, ".config", "agent-deck")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("default_tool = \"shell\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session.ClearUserConfigCache()
	t.Cleanup(session.ClearUserConfigCache)

	const groupPath = "test-home/nested"
	source := session.NewInstanceWithGroupAndTool("recent-shell", t.TempDir(), groupPath, "shell")
	h := NewHome()
	h.instances = []*session.Instance{source}
	h.groupTree = session.NewGroupTree(h.instances)
	group := h.groupTree.Groups[groupPath]
	h.flatItems = []session.Item{{Type: session.ItemTypeGroup, Group: group}}
	h.cursor = 0
	h.width, h.height = 120, 40
	return h, filepath.Join(home, "agent-deck", "groups", groupPath)
}

func assertGroupHomeAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("group home %q exists before launching the session, stat error: %v", path, err)
	}
}

func assertGroupHomeSession(t *testing.T, cmd tea.Cmd, wantPath string) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no session creation command")
	}
	result := cmd()
	msg, ok := result.(sessionCreatedMsg)
	if !ok || msg.err != nil || msg.instance == nil {
		t.Fatalf("session creation failed: %+v", result)
	}
	t.Cleanup(func() { _ = msg.instance.KillAndWait() })
	if msg.instance.ProjectPath != wantPath {
		t.Fatalf("session path = %q, want %q", msg.instance.ProjectPath, wantPath)
	}
}
