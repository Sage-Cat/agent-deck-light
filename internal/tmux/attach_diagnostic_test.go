package tmux

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestNestedAttachTargetsSameServer(t *testing.T) {
	t.Setenv("TMUX", "/tmp/fixture.sock,123,0")
	t.Setenv("TMUX_PANE", "%2")
	t.Setenv("TMUX_TMPDIR", "/tmp/fixture-temp")

	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"outer socket", []string{"-u", "attach-session", "-t", "fixture"},
			[]string{"-u", "-S", "/tmp/fixture.sock", "attach-session", "-t", "fixture"}},
		{"explicit named socket", []string{"-u", "-L", "work", "attach-session"},
			[]string{"-u", "-L", "work", "attach-session"}},
		{"explicit default socket", []string{"-u", "-L", "default", "attach-session"},
			[]string{"-u", "-L", "default", "attach-session"}},
		{"explicit socket path", []string{"-u", "-S/tmp/other.sock", "attach-session"},
			[]string{"-u", "-S/tmp/other.sock", "attach-session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := withoutOuterTmux(exec.Command("tmux", tc.args...))
			if got, want := strings.Join(cmd.Args[1:], " "), strings.Join(tc.want, " "); got != want {
				t.Fatalf("attach arguments = %q, want %q", got, want)
			}
			got := strings.Join(cmd.Env, "\n")
			if strings.Contains(got, "\nTMUX=") || strings.Contains(got, "\nTMUX_PANE=") ||
				!strings.Contains(got, "TMUX_TMPDIR=/tmp/fixture-temp") {
				t.Fatal("attach must clear the inherited pane identity only")
			}
		})
	}
}

func TestAttachDiagnosticOnlyReportsTmuxFailures(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tc := range []struct {
		name, output, want string
		exit               error
	}{
		{"normal exit", "[exited]", "", nil},
		{"normal detach", "[detached (from session fixture)]", "", exit},
		{"outer tmux", "\x1b[31msessions should be nested with care, unset $TMUX to force\x1b[0m",
			"tmux refused to attach from inside another tmux pane", exit},
		{"gone session", "old pane output\r\ncan't find session: fixture\r\n",
			"the tmux session is no longer available", exit},
		{"unrecognized output", strings.Repeat("pane output", 200),
			"tmux attach failed: exit status 1", exit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tail attachDiagnostic
			if n, err := tail.Write([]byte(tc.output)); err != nil || n != len(tc.output) {
				t.Fatalf("write = %d, %v", n, err)
			}
			if len(tail.tail) > attachDiagnosticLimit {
				t.Fatal("tail exceeded its size limit")
			}
			err := tail.failure(tc.exit)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("normal exit reported as failure: %v", err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("failure = %v, want %q", err, tc.want)
			}
		})
	}
}
