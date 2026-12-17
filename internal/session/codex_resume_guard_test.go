package session

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreviouslyLaunchedCodexWithoutBindingCannotStartFresh(t *testing.T) {
	skipIfNoTmuxBinary(t)
	for name, launch := range map[string]func(*Instance) error{
		"start":   (*Instance).Start,
		"message": func(i *Instance) error { return i.StartWithMessage("test prompt") },
		"restart": (*Instance).Restart,
	} {
		t.Run(name, func(t *testing.T) {
			inst := NewInstanceWithTool(t.Name(), t.TempDir(), "codex")
			inst.LaunchedTool = "codex"
			t.Cleanup(func() {
				if inst.tmuxSession.Exists() {
					_ = inst.tmuxSession.Kill()
				}
				codexDetections.Wait()
			})
			err := launch(inst)
			if err == nil || !strings.Contains(err.Error(), "conversation ID") {
				t.Fatalf("launch without the prior Codex conversation ID: %v", err)
			}
			if inst.tmuxSession.Exists() {
				t.Fatal("launch created a replacement pane")
			}
		})
	}
}

func TestPostStartSyncCodexCapturesLateWriterLock(t *testing.T) {
	const id = "018fbadf-baaf-7a12-a11a-000000000001"
	t.Setenv("CODEX_HOME", t.TempDir())
	inst := NewInstanceWithTool(t.Name(), t.TempDir(), "codex")
	original := codexPaneOpenPaths
	t.Cleanup(func() { codexPaneOpenPaths = original })
	calls := 0
	codexPaneOpenPaths = func(pane *Instance, _ *StatusUpdatePass) ([]string, error) {
		calls++
		if calls == 1 {
			return nil, nil
		}
		return []string{filepath.Join(pane.getCodexHomeDir(), "thread-writer-locks", id+".lock")}, nil
	}
	inst.PostStartSync(time.Second)
	if inst.CodexSessionID != id {
		t.Fatalf("post-start sync did not bind the pane's writer lock: %q", inst.CodexSessionID)
	}
}
