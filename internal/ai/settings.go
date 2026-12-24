package ai

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Maderaojen/foruli/internal/core"
)

const settingsVersion = 1

// Reads is raised whenever Look sends more than before: every folder is then
// asked about again.
const Reads = 1

// Settings is ai.toml, beside groups.toml: the tool to use, and which folders
// the person let which tool know about.
type Settings struct {
	Version int       `toml:"version"`
	Tool    string    `toml:"tool,omitempty"`
	Command string    `toml:"command,omitempty"`
	Allowed []Allowed `toml:"allowed,omitempty"`
}

// Allowed is one answer to the question whether a tool may know about a folder.
type Allowed struct {
	Path    string `toml:"path"`
	Tool    string `toml:"tool,omitempty"`
	Command string `toml:"command,omitempty"`
	Reads   int    `toml:"reads"`
	Since   string `toml:"since"`
}

// SettingsFile is where they are for a groups.toml.
func SettingsFile(groups string) string { return filepath.Join(filepath.Dir(groups), "ai.toml") }

// LoadSettings reads file, or gives empty settings when there is none.
func LoadSettings(file string) (*Settings, error) {
	s := &Settings{Version: settingsVersion}
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		_, err = toml.Decode(string(text), s)
	}
	if err != nil {
		return nil, core.Fail("ai-settings", "file", core.Short(file), "reason", err.Error())
	}
	if s.Version != settingsVersion {
		return nil, core.Fail("config-version", "file", core.Short(file), "version", "?")
	}
	return s, nil
}

const about = `# The AI tool that Foruli asks for groups, and the folders you let it know about.
# Remove an [[allowed]] part to be asked again.

`

// Save writes them, all or nothing.
func (s *Settings) Save(file string) error {
	var b bytes.Buffer
	b.WriteString(about)
	err := toml.NewEncoder(&b).Encode(s)
	if err == nil {
		err = core.WriteFile(file, b.Bytes(), 0o600)
	}
	if err != nil {
		return core.Fail("config-write", "file", core.Short(file), "reason", err.Error())
	}
	return nil
}

// Chosen is the tool to use, if there is one.
func (s *Settings) Chosen() (Tool, bool) {
	if s.Command != "" {
		t, err := Own(s.Command)
		return t, err == nil
	}
	return byID(s.Tool)
}

// Choose makes t the tool to use.
func (s *Settings) Choose(t Tool) { s.Tool, s.Command = t.ID, t.Command }

// Allows reports whether t may know about dir.
func (s *Settings) Allows(dir string, t Tool) bool {
	return slices.ContainsFunc(s.Allowed, func(a Allowed) bool { return a.is(dir, t) && a.Reads >= Reads })
}

func (a Allowed) is(dir string, t Tool) bool {
	return a.Tool == t.ID && a.Command == t.Command && a.Path == Folder(dir)
}

// Folder is what an answer about dir is kept under: where dir is now. What was
// kept is only compared, never followed, or a folder that is replaced by a link
// would give its permission to another one.
func Folder(dir string) string { return core.Short(core.Real(dir)) }

// Allow records that t may know about dir.
func (s *Settings) Allow(dir string, t Tool) {
	s.Forbid(dir, t)
	s.Allowed = append(s.Allowed, Allowed{Folder(dir), t.ID, t.Command, Reads, time.Now().Format(time.DateOnly)})
}

// Forbid takes that back.
func (s *Settings) Forbid(dir string, t Tool) {
	s.Allowed = slices.DeleteFunc(s.Allowed, func(a Allowed) bool { return a.is(dir, t) })
}
