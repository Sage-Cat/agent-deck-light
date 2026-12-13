package tmux

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

const attachDiagnosticLimit = 1024

// attachDiagnostic keeps only the end of the attach client's output in memory.
// Pane output is never included in an error. Only known tmux messages are used.
type attachDiagnostic struct {
	mu   sync.Mutex
	tail []byte
}

func (d *attachDiagnostic) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(p) >= attachDiagnosticLimit {
		d.tail = append(d.tail[:0], p[len(p)-attachDiagnosticLimit:]...)
		return len(p), nil
	}
	if overflow := len(d.tail) + len(p) - attachDiagnosticLimit; overflow > 0 {
		copy(d.tail, d.tail[overflow:])
		d.tail = d.tail[:len(d.tail)-overflow]
	}
	d.tail = append(d.tail, p...)
	return len(p), nil
}

func (d *attachDiagnostic) failure(err error) error {
	if err == nil {
		return nil
	}
	d.mu.Lock()
	text := strings.TrimSpace(ansi.Strip(string(d.tail)))
	d.mu.Unlock()
	line := strings.ToLower(strings.TrimSpace(text[strings.LastIndexAny(text, "\r\n")+1:]))
	switch {
	case strings.HasPrefix(line, "[detached"), line == "[exited]":
		return nil
	case strings.HasPrefix(line, "sessions should be nested with care"):
		return errors.New("tmux refused to attach from inside another tmux pane")
	case strings.HasPrefix(line, "can't find session"), line == "no sessions":
		return errors.New("the tmux session is no longer available")
	case strings.HasPrefix(line, "error connecting to"), strings.HasPrefix(line, "no server running on"):
		return errors.New("could not connect to the tmux server")
	case strings.HasPrefix(line, "open terminal failed"), strings.HasPrefix(line, "missing or unsuitable terminal"):
		return errors.New("tmux could not use this terminal")
	case strings.HasPrefix(line, "protocol version mismatch"):
		return errors.New("the tmux client and server use different protocol versions")
	default:
		return fmt.Errorf("tmux attach failed: %w", err)
	}
}
