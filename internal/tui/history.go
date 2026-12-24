package tui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Maderaojen/foruli/internal/core"
)

// The changes that can be undone are kept beside groups.toml, so that Ctrl+Z
// also works the next time. Losing them only loses that.
const (
	historySize    = 20
	historyVersion = 1
)

type history struct {
	Version int    `json:"version"`
	Steps   []step `json:"steps"`
}

func historyFile(groups string) string { return filepath.Join(filepath.Dir(groups), "undo.json") }

// recall gets the changes made before, unless the file was changed since.
func (m *model) recall() {
	b, err := os.ReadFile(historyFile(m.File))
	var h history
	if err != nil || json.Unmarshal(b, &h) != nil || h.Version != historyVersion || len(h.Steps) == 0 {
		return
	}
	if now, err := (core.Store{File: m.File}).Text(); err == nil && now == h.Steps[len(h.Steps)-1].After {
		m.undo = h.Steps
	}
}

// remember keeps the last changes. A draft is not worth keeping.
func (m *model) remember() {
	if m.draft != nil || m.File == "" {
		return
	}
	steps := m.undo[max(len(m.undo)-historySize, 0):]
	if b, err := json.Marshal(history{historyVersion, steps}); err == nil {
		_ = core.WriteFile(historyFile(m.File), b, 0o600)
	}
}

// record adds a change that can be undone. When someone else changed the file
// since the last one, those before it are dropped: undoing them would undo that
// change too.
func (m *model) record(before, after string, quiet bool) {
	if len(m.undo) > 0 && m.undo[len(m.undo)-1].After != before {
		m.undo = nil
	}
	m.undo = append(m.undo, step{before, after, m.Dir, quiet})
	m.remember()
}
