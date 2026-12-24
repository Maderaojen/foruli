package tui

import (
	"context"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Maderaojen/specula/panel"

	"github.com/Maderaojen/foruli/internal/core"
)

// previewState is what the panel shows, and what is being made for it.
type previewState struct {
	want   previewKey
	have   previewKey
	lines  []string
	cancel context.CancelFunc
}

type previewKey struct {
	path   string
	w, h   int
	folder bool
}

type (
	previewTick previewKey
	previewMsg  struct {
		key   previewKey
		lines []string
	}
)

func (p *previewState) done(msg previewMsg) {
	if msg.key == p.want {
		p.have, p.lines = msg.key, msg.lines
	}
}

// refresh asks for the preview of what the cursor is on. It waits a moment, so
// holding an arrow key does not read every file on the way.
func (m *model) refresh() tea.Cmd {
	key := previewKey{}
	if b := m.boxes(); b.previewW > 0 && m.pager == nil {
		if item := m.item(); item != nil && item.Kind != core.Missing {
			key = previewKey{filepath.Join(m.Dir, item.Name), b.previewW, b.previewH, item.Kind == core.Folder}
		}
	}
	p := &m.preview
	if key == p.want {
		return nil
	}
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.want = key
	if key.path == "" {
		return nil
	}
	return tea.Tick(40*time.Millisecond, func(time.Time) tea.Msg { return previewTick(key) })
}

func (m *model) render(tick previewTick) tea.Cmd {
	key := previewKey(tick)
	if key != m.preview.want {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.preview.cancel = cancel
	options := m.Options
	return func() tea.Msg {
		draw := panel.Render
		if key.folder {
			draw = options.inside
		}
		lines, err := draw(ctx, key.path, key.w, key.h)
		if err != nil {
			return nil
		}
		return previewMsg{key, lines}
	}
}
