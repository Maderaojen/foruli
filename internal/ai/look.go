package ai

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/Maderaojen/foruli/internal/core"
)

// Entry is what the tool is told about one entry. Changing what is in here
// raises Reads.
type Entry struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	Folder   bool     `json:"folder,omitempty"`
	About    string   `json:"about,omitempty"`
	Contains []string `json:"contains,omitempty"`
	Group    string   `json:"group,omitempty"`
}

// secret is names whose content, and the names in them, are nobody's business.
var secret = regexp.MustCompile(`(?i)(secret|passw|credential|token|private|id_(rsa|dsa|ecdsa|ed25519)|\.(pem|key|p12|pfx|kdbx|keystore|jks|gpg|asc|ovpn)$|^env(\.|$))`)

// room is the most text about all entries together; many entries get less each.
const room = 160 << 10

// Look reads what there is to know about names of dir: for a folder its first
// README paragraph and project description, and the names directly in it. Hidden
// entries, secrets, and links to such or out of dir are left out.
func Look(dir string, items []core.Entry) []Entry {
	each := min(room/max(len(items), 1), 1200)
	out := make([]Entry, 0, len(items))
	for i, item := range items {
		e := Entry{ID: i + 1, Name: item.Name, Folder: item.Kind == core.Folder}
		path := filepath.Join(dir, item.Name)
		if e.Folder && !private(item.Name) && open(path, dir) {
			e.About, e.Contains = inside(path, each)
		}
		out = append(out, e)
	}
	return out
}

func inside(path string, most int) (about string, names []string) {
	found, err := core.Scan(path, false)
	if err != nil {
		return "", nil
	}
	var entries []core.Entry
	for _, e := range found {
		if !private(e.Name) && open(filepath.Join(path, e.Name), path) {
			entries = append(entries, e)
		}
	}
	about = core.About(path, entries)
	if d := described(path, entries); d != "" && !strings.Contains(about, d) {
		about = strings.TrimSpace(d + "\n" + about)
	}
	about = cut(about, most/2)
	left := most - len(about)
	for _, e := range entries {
		name := e.Name
		if e.Kind == core.Folder {
			name += "/"
		}
		if left -= len(name) + 3; left < 0 || len(names) == 40 {
			break
		}
		names = append(names, name)
	}
	return about, names
}

// described is what the project file among entries says the project is.
func described(dir string, entries []core.Entry) string {
	for _, e := range entries {
		if e.Kind != core.File {
			continue
		}
		var d struct {
			Description string
			Package     struct{ Description any }
			Project     struct{ Description string }
		}
		switch e.Name {
		case "package.json", "composer.json":
			_ = json.Unmarshal(start(filepath.Join(dir, e.Name)), &d)
		case "Cargo.toml", "pyproject.toml":
			_ = toml.Unmarshal(start(filepath.Join(dir, e.Name)), &d)
		}
		for _, s := range []any{d.Description, d.Package.Description, d.Project.Description} {
			if s, _ := s.(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// start is the first part of an ordinary file.
func start(path string) []byte {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	return b
}

func private(name string) bool { return strings.HasPrefix(name, ".") || secret.MatchString(name) }

// open reports whether path, with every link followed, is in dir with nothing
// private on the way: README.md may be a link to .git/config.
func open(path, dir string) bool {
	rel, err := filepath.Rel(core.Real(dir), core.Real(path))
	return err == nil && !slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), private)
}

func cut(s string, most int) string {
	if len(s) <= most {
		return s
	}
	return strings.ToValidUTF8(s[:most], "")
}
