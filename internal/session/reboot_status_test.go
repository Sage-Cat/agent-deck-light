package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/procowner"
	"github.com/asheshgoplani/agent-deck/internal/tmux"
)

// A session whose process went down with the host is not a crash. Its
// ownership receipt names the boot of its last spawn and survives the reboot;
// once that boot differs from the current one, a pane that vanished without an
// exit status reads as stopped. An exit status, a receipt from the current
// boot and a missing receipt keep the existing verdict.

const (
	rebootTestBootBefore = "boot-before-restart"
	rebootTestBootNow    = "boot-after-restart"
)

func isolateRebootStatus(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	prober := newSessionFakeProber()
	prober.boot = rebootTestBootNow
	t.Cleanup(swapOwnershipProbe(t, prober, &countingSignaler{}))
}

func writeRebootTestReceipt(t *testing.T, instanceID, boot string) {
	t.Helper()
	receipt := &procowner.Receipt{
		Version:    procowner.ReceiptVersion,
		InstanceID: instanceID,
		Generation: 1,
		State:      procowner.StateLive,
		Provider:   "session_fake",
		BootID:     boot,
		CreatedAt:  time.Now().Unix(),
		Leader:     procowner.Member{PID: 4242, StartID: "5000", UID: os.Getuid(), Role: procowner.RoleLeader},
	}
	_, err := ownershipStore().Commit(instanceID, func(*procowner.Receipt) (*procowner.Receipt, error) {
		return receipt, nil
	})
	if err != nil {
		t.Fatalf("write receipt: %v", err)
	}
}

type rebootStatusCase struct {
	name         string
	tool         string
	command      string
	trackExit    bool
	exitReceipt  string
	hookStatus   string
	boot         string
	wantStatus   Status
	wantSubstate Substate
}

func rebootStatusCases() []rebootStatusCase {
	return []rebootStatusCase{
		{name: "hook-tool-without-hook-earlier-boot", tool: "claude", boot: rebootTestBootBefore,
			wantStatus: StatusStopped, wantSubstate: SubstateNone},
		{name: "hook-tool-mid-turn-earlier-boot", tool: "claude", hookStatus: "running", boot: rebootTestBootBefore,
			wantStatus: StatusStopped, wantSubstate: SubstateNone},
		{name: "plain-shell-earlier-boot", tool: "shell", command: "sleep 600", boot: rebootTestBootBefore,
			wantStatus: StatusStopped, wantSubstate: SubstateNone},
		{name: "tracked-failure-earlier-boot", tool: "shell", command: "exit 3", trackExit: true, exitReceipt: "3\n",
			boot: rebootTestBootBefore, wantStatus: StatusError, wantSubstate: SubstateProcessExited},
		{name: "hook-tool-without-hook-current-boot", tool: "claude", boot: rebootTestBootNow,
			wantStatus: StatusError, wantSubstate: SubstateUnknownExit},
		{name: "hook-tool-mid-turn-current-boot", tool: "claude", hookStatus: "running", boot: rebootTestBootNow,
			wantStatus: StatusError, wantSubstate: SubstateNone},
		{name: "hook-tool-without-receipt", tool: "claude",
			wantStatus: StatusError, wantSubstate: SubstateUnknownExit},
	}
}

func (c rebootStatusCase) instance(t *testing.T) *Instance {
	t.Helper()
	inst := &Instance{
		ID:               "reboot-" + c.name,
		Tool:             c.tool,
		Command:          c.command,
		TrackCommandExit: c.trackExit,
		Status:           StatusError,
		CreatedAt:        time.Now().Add(-2 * time.Hour),
		LastStartedAt:    time.Now().Add(-time.Hour),
		hookStatus:       c.hookStatus,
	}
	inst.tmuxSession = tmux.ReconnectSessionLazy("absent-"+inst.ID, inst.ID, "", "", "inactive")
	inst.tmuxSession.SocketName = "reboot-status-absent"
	if c.boot != "" {
		writeRebootTestReceipt(t, inst.ID, c.boot)
	}
	if c.exitReceipt != "" {
		path := commandExitReceiptPath(inst.ID)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(c.exitReceipt), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return inst
}

func assertRebootStatus(t *testing.T, inst *Instance, c rebootStatusCase) {
	t.Helper()
	if got := inst.GetStatusThreadSafe(); got != c.wantStatus {
		t.Fatalf("status=%s, want %s", got, c.wantStatus)
	}
	if c.wantStatus == StatusStopped {
		return
	}
	if got := inst.HistoricalSubstate(); got != c.wantSubstate {
		t.Fatalf("substate=%s, want %s", got, c.wantSubstate)
	}
}

// The CLI path (`list --json`, `status`, `session show`) classifies a stored
// error row whose session the listing shows absent.
func TestStatusBootChanged_CLIAbsentErrorRows(t *testing.T) {
	for _, c := range rebootStatusCases() {
		t.Run(c.name, func(t *testing.T) {
			isolateRebootStatus(t)
			old := listStatusSessionNames
			t.Cleanup(func() { listStatusSessionNames = old })
			listStatusSessionNames = func(string) (map[string]struct{}, error) {
				return map[string]struct{}{}, nil
			}
			inst := c.instance(t)

			for pass := 1; pass <= 2; pass++ {
				refresh, cached := CLIStatusCandidates([]*Instance{inst})
				if len(refresh) != 0 || !cached[inst] {
					t.Fatalf("pass %d: absent row left the shared inventory path: refresh=%d", pass, len(refresh))
				}
				assertRebootStatus(t, inst, c)
			}
		})
	}
}

// The TUI poll path classifies a dead pane through applyTerminatedPaneStatusOf
// with i.mu released for the probe.
func TestStatusBootChanged_PollDeadPane(t *testing.T) {
	for _, c := range rebootStatusCases() {
		t.Run(c.name, func(t *testing.T) {
			isolateRebootStatus(t)
			inst := c.instance(t)
			inst.paneDeadExitStatusForTest = func() (int, bool) { return 0, false }

			inst.mu.Lock()
			inst.applyTerminatedPaneStatusOf(nil, inst.tmuxSession)
			inst.mu.Unlock()
			assertRebootStatus(t, inst, c)
		})
	}
}

// A row without a tmux session object takes terminatedPaneStatusFor.
func TestStatusBootChanged_NoTmuxSession(t *testing.T) {
	for _, c := range rebootStatusCases() {
		t.Run(c.name, func(t *testing.T) {
			isolateRebootStatus(t)
			inst := c.instance(t)
			inst.tmuxSession = nil

			inst.mu.Lock()
			inst.Status = inst.terminatedPaneStatusFor(nil)
			inst.mu.Unlock()
			assertRebootStatus(t, inst, c)
		})
	}
}

// A start that fails in the current boot passes the ownership guard first,
// which retires the receipt from the earlier boot. The failure therefore keeps
// its error verdict instead of reading as a reboot loss.
func TestStatusBootChanged_FailedStartInCurrentBootStaysError(t *testing.T) {
	skipIfNoTmuxBinary(t)
	isolateRebootStatus(t)
	ClearUserConfigCache()
	t.Cleanup(ClearUserConfigCache)
	old := listStatusSessionNames
	t.Cleanup(func() { listStatusSessionNames = old })
	listStatusSessionNames = func(string) (map[string]struct{}, error) {
		return map[string]struct{}{}, nil
	}

	missing := filepath.Join(t.TempDir(), "missing-project")
	inst := NewInstance("reboot-failed-start", missing)
	inst.Command = "sleep 600"
	inst.TmuxSocketName = "reboot-failed-start"
	inst.GetTmuxSession().SocketName = inst.TmuxSocketName
	inst.LastStartedAt = time.Now().Add(-time.Hour)
	writeRebootTestReceipt(t, inst.ID, rebootTestBootBefore)

	if err := inst.Start(); err == nil {
		_ = inst.Kill()
		t.Fatal("Start succeeded with a missing project path")
	}
	if receipt, err := ownershipStore().Load(inst.ID); err != nil || receipt != nil {
		t.Fatalf("receipt from the earlier boot survived the start attempt: receipt=%v err=%v", receipt, err)
	}

	inst.SetStatusThreadSafe(StatusError)
	CLIStatusCandidates([]*Instance{inst})
	if got := inst.GetStatusThreadSafe(); got != StatusError {
		t.Fatalf("CLI status after a failed start=%s, want error", got)
	}
	inst.mu.Lock()
	inst.paneDeadExitStatusForTest = func() (int, bool) { return 0, false }
	inst.applyTerminatedPaneStatusOf(nil, inst.tmuxSession)
	inst.mu.Unlock()
	if got := inst.GetStatusThreadSafe(); got != StatusError {
		t.Fatalf("poll status after a failed start=%s, want error", got)
	}
}
