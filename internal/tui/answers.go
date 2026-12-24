package tui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Maderaojen/foruli/internal/core"
)

// answersFile, beside groups.toml, is there once someone said "Not now" to setting
// up the shell. Without it they are asked; that is all it is for.
func answersFile(groups string) string {
	return filepath.Join(filepath.Dir(groups), "view.toml")
}

const notNow = `# Foruli offered to set up your shell and you chose "Not now".
# To set it up, run: lsgr setup
# To be asked again, delete this file.
version = 1
shell_setup = "not now"
`

func (o Options) notNow() bool {
	b, err := os.ReadFile(answersFile(o.File))
	return err == nil && strings.Contains(string(b), `shell_setup = "not now"`)
}

// rememberNotNow: when it cannot be saved, the question only comes back.
func (o Options) rememberNotNow() {
	if o.File != "" {
		_ = core.WriteFile(answersFile(o.File), []byte(notNow), 0o644)
	}
}
