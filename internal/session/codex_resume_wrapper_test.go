package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/tmux"
)

func TestCodexResumeThroughConfiguredWrapper(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fixture uses the Linux pane file-descriptor probe")
	}
	skipIfNoTmuxBinary(t)
	// Use a fresh config cache and the package TestMain's private tmux socket.
	if os.Getenv("AGENTDECK_TEST_CODEX_RESUME_WRAPPER") == "" {
		t.Setenv("AGENTDECK_TEST_CODEX_RESUME_WRAPPER", "1")
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		// #nosec G204 -- only relaunches this test executable with a fixed test name.
		cmd := exec.Command(exe, "-test.run=^TestCodexResumeThroughConfiguredWrapper$", "-test.v")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("wrapper regression in isolated process: %v\n%s", err, output)
		}
		return
	}

	// Use TestMain's isolated HOME, which is also the tmux server's HOME
	// for the default Codex case. Changing HOME here affects only this
	// process and would leave the fixture pane with a different default.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	configDir := filepath.Join(home, ".config", "agent-deck")
	wrapper := filepath.Join(home, "bin", "codex")
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(configDir))
	t.Setenv("PATH", filepath.Dir(wrapper)+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, dir := range []string{configDir, filepath.Dir(wrapper)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte(fmt.Sprintf("[codex]\ncommand = %q\n", wrapper)), 0o644); err != nil {
		t.Fatal(err)
	}
	const launcher = `#!/bin/sh
[ -t 0 ] || exit 0
trap 'exit 0' INT
printf '%s\000' "$0" "${CODEX_HOME:-$HOME/.codex}" "$@" > .codex-launch.tmp
mv .codex-launch.tmp .codex-launch
IFS= read -r line || exit 0
IFS= read -r rollout < .codex-rollout || exit 0
exec 3< "$rollout"
: > .codex-ready
while IFS= read -r line; do :; done
`
	if err := os.WriteFile(wrapper, []byte(launcher), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := GetCodexCommand(); got != wrapper {
		t.Fatalf("configured command = %q, want %q", got, wrapper)
	}

	for _, name := range []string{"default_home", "explicit_home"} {
		t.Run(name, func(t *testing.T) {
			codexHome := filepath.Join(home, ".codex")
			t.Setenv("CODEX_HOME", "")
			if name == "explicit_home" {
				codexHome = t.TempDir()
				t.Setenv("CODEX_HOME", codexHome)
			}
			cwd := t.TempDir()
			inst := NewInstanceWithTool("codex-wrapper-"+name, cwd, "codex")
			inst.Command = "codex"
			inst.tmuxSession.RunCommandAsInitialProcess = true
			t.Cleanup(func() {
				codexDetections.Wait()
				if inst.tmuxSession != nil && inst.tmuxSession.Exists() {
					_ = inst.tmuxSession.KillAndWait()
				}
			})
			if err := inst.tmuxSession.Start(inst.buildCodexCommand(inst.Command)); err != nil {
				t.Fatalf("start fixture pane: %v", err)
			}
			checkCodexWrapperLaunch(t, cwd, wrapper, codexHome, "")
			storage, err := NewStorageWithProfile("_test-codex-wrapper-" + name)
			if err != nil {
				t.Fatalf("open fixture storage: %v", err)
			}
			defer storage.Close()
			inst = persistAndReload(t, storage, inst, StatusWaiting)
			if inst.CodexSessionID != "" {
				t.Fatalf("initial binding = %q, want empty", inst.CodexSessionID)
			}

			id := generateUUID()
			now := time.Now()
			rollout := writeRollout(t, codexHome, id, cwd, "", "", now.Add(-time.Second))
			writeRolloutSource(t, codexHome, generateUUID(), cwd, "", `"vscode"`, "", now)
			if err := os.WriteFile(filepath.Join(cwd, ".codex-rollout"), []byte(rollout+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := inst.tmuxSession.SendKeysAndEnter("first turn"); err != nil {
				t.Fatalf("send synthetic first turn: %v", err)
			}
			waitForCodexWrapperFile(t, filepath.Join(cwd, ".codex-ready"))
			if got, _, err := inst.queryCodexSessionFromProcessFiles(nil); err != nil || got != id {
				t.Fatalf("fixture pane probe = %q, %v, want %q", got, err, id)
			}
			// A successful pane probe must survive a reload without a full save.
			inst.UpdateCodexSession(nil)
			if got := inst.CodexSessionID; got != id {
				t.Fatalf("detected binding = %q, want %q", got, id)
			}

			reload := func() *Instance {
				instances, _, err := storage.LoadWithGroups()
				if err != nil || len(instances) != 1 {
					t.Fatalf("reload fixture: %v (%d instances)", err, len(instances))
				}
				if got := instances[0].CodexSessionID; got != id {
					t.Fatalf("binding reloaded from tool_data.codex_session_id = %q, want %q", got, id)
				}
				return instances[0]
			}
			inst = reload()
			if _, err := tmux.OutputBounded(inst.TmuxSocketName, "set-option", "-w", "-t", inst.tmuxSession.Name, "remain-on-exit", "on"); err != nil {
				t.Fatalf("keep interrupted fixture pane: %v", err)
			}
			if _, err := tmux.OutputBounded(inst.TmuxSocketName, "send-keys", "-t", inst.tmuxSession.Name, "C-c"); err != nil {
				t.Fatalf("interrupt fixture pane: %v", err)
			}
			for _, recreate := range []bool{false, true} {
				if recreate {
					if err := inst.tmuxSession.KillAndWait(); err != nil {
						t.Fatalf("remove fixture tmux session: %v", err)
					}
					inst = reload()
				}
				previous := inst.tmuxSession
				if err := inst.Restart(); err != nil {
					t.Fatalf("restart with recreate=%t: %v", recreate, err)
				}
				if got := inst.tmuxSession != previous; got != recreate {
					t.Fatalf("tmux session recreated = %t, want %t", got, recreate)
				}
				checkCodexWrapperLaunch(t, cwd, wrapper, codexHome, id)
			}
			// The old process must still hold the real rollout open when the
			// fresh restart clears its binding but has not stopped the pane.
			readyPath := filepath.Join(cwd, ".codex-ready")
			if err := os.Remove(readyPath); err != nil {
				t.Fatal(err)
			}
			if err := inst.tmuxSession.SendKeysAndEnter("turn before fresh restart"); err != nil {
				t.Fatalf("send turn before fresh restart: %v", err)
			}
			waitForCodexWrapperFile(t, readyPath)
			if got, _, err := inst.queryCodexSessionFromProcessFiles(nil); err != nil || got != id {
				t.Fatalf("old pane probe = %q, %v, want %q", got, err, id)
			}

			previousBindingCleared := restartFreshBindingCleared
			restartFreshBindingCleared = func(current *Instance) {
				current.updateCodexSession(nil, true)
				if current.CodexSessionID != "" {
					t.Errorf("old pane rebound discarded ID %q during fresh restart", current.CodexSessionID)
				}
				current.UpdateHookStatus(&HookStatus{
					Status: "waiting", SessionID: id, Event: "agent-turn-complete", UpdatedAt: time.Now(),
				})
				if current.CodexSessionID != "" {
					t.Errorf("old hook rebound discarded ID %q during fresh restart", current.CodexSessionID)
				}
			}
			t.Cleanup(func() { restartFreshBindingCleared = previousBindingCleared })
			if err := inst.RestartFresh(); err != nil {
				t.Fatalf("restart fresh: %v", err)
			}
			checkCodexWrapperLaunch(t, cwd, wrapper, codexHome, "")
			codexDetections.Wait()
			instances, _, err := storage.LoadWithGroups()
			if err != nil || len(instances) != 1 {
				t.Fatalf("reload fresh fixture: %v (%d instances)", err, len(instances))
			}
			if got := instances[0].CodexSessionID; got != "" {
				t.Fatalf("discarded binding survived fresh restart: %q", got)
			}
			missing := generateUUID()
			inst.CodexSessionID = missing
			if command := inst.buildCodexCommand(inst.Command); inst.CodexSessionID != missing || !strings.Contains(command, " resume "+missing) {
				t.Fatal("missing rollout changed the exact resume target")
			}
		})
	}
}

func TestManagedCodexBootstrapIgnoresForeignRollout(t *testing.T) {
	skipIfNoTmuxBinary(t)
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	cwd := t.TempDir()
	inst := NewInstanceWithTool("managed-codex-bootstrap", cwd, "codex")
	inst.Command = "codex"
	inst.tmuxSession.RunCommandAsInitialProcess = true
	// The managed pane has not opened its rollout. A sibling can create an
	// otherwise valid user rollout in the same directory during that window.
	if err := inst.tmuxSession.Start("sleep 30"); err != nil {
		t.Fatalf("start fixture pane: %v", err)
	}
	t.Cleanup(func() { _ = inst.tmuxSession.KillAndWait() })
	storage, err := NewStorageWithProfile("_test-codex-foreign-rollout")
	if err != nil {
		t.Fatalf("open fixture storage: %v", err)
	}
	defer storage.Close()
	inst = persistAndReload(t, storage, inst, StatusWaiting)
	inst.CodexStartedAt = time.Now().Add(-time.Second).UnixMilli()
	foreign := generateUUID()
	writeRollout(t, codexHome, foreign, cwd, "", "", time.Now())
	inst.updateCodexSession(nil, true)
	if got := inst.CodexSessionID; got != "" {
		t.Fatalf("bound foreign rollout %q, expected no owned rollout", got)
	}
	instances, _, err := storage.LoadWithGroups()
	if err != nil || len(instances) != 1 {
		t.Fatalf("reload fixture: %v (%d instances)", err, len(instances))
	}
	if got := instances[0].CodexSessionID; got != "" {
		t.Fatalf("persisted foreign rollout %q, expected no owned rollout", got)
	}
}

func waitForCodexWrapperFile(t *testing.T, path string) []byte {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		data, err := os.ReadFile(path)
		if err == nil {
			return data
		}
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	t.Fatalf("timed out waiting for wrapper file %s", path)
	return nil
}

func checkCodexWrapperLaunch(t *testing.T, cwd, wrapper, home, id string) {
	t.Helper()
	path := filepath.Join(cwd, ".codex-launch")
	data := waitForCodexWrapperFile(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	if len(args) < 2 {
		t.Fatalf("wrapper launch reported %d fields, want executable and home", len(args))
	}
	if args[0] != wrapper || args[1] != home {
		t.Fatalf("wrapper = %q, home = %q; want %q and %q", args[0], args[1], wrapper, home)
	}
	if id == "" {
		if slices.Contains(args[2:], "resume") {
			t.Fatalf("fresh launch received resume arguments: %q", args[2:])
		}
		return
	}
	if len(args) < 4 || args[len(args)-2] != "resume" || args[len(args)-1] != id {
		t.Fatalf("wrapper arguments = %q, want final arguments resume %s", args[2:], id)
	}
}
