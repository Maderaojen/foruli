// Package ai asks an AI tool on this computer to propose groups. The tool gets
// text and gives text: it never sees or changes groups.toml. What it answers is
// only ever read as names of groups for entries that were asked about.
package ai

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Maderaojen/foruli/internal/core"
)

// Tool is a command that reads a request on standard input and answers on
// standard output. Nothing else is asked of it.
type Tool struct {
	ID      string // of a known tool; "" for the person's own command
	Name    string // what people call it
	Command string // as one would type it, when it is the person's own
	// TextOnly: the arguments leave it no way to open files itself.
	TextOnly bool
	args     []string
}

// known are only ready-made commands: any other works as the person's own.
var known = []Tool{
	{ID: "claude", Name: "Claude Code", TextOnly: true,
		args: []string{"claude", "--print", "--tools", "", "--safe-mode", "--no-session-persistence"}},
	{ID: "codex", Name: "Codex",
		args: []string{"codex", "exec", "--sandbox", "read-only", "--skip-git-repo-check", "--ephemeral", "-"}},
	{ID: "copilot", Name: "Copilot CLI",
		args: []string{"copilot", "--silent", "--no-ask-user", "--no-custom-instructions", "--disable-builtin-mcps",
			"--disable-mcp-server=computer-use", "--deny-tool=shell,write,url"}},
	{ID: "gemini", Name: "Gemini CLI",
		args: []string{"gemini", "--approval-mode", "plan", "--prompt", "Answer the request above."}},
	{ID: "llm", Name: "llm", TextOnly: true,
		args: []string{"llm", "prompt", "--no-stream", "--no-log"}},
}

// ollama has no model of its own to fall back on, so each model is a tool. It is
// not TextOnly: models that see pictures get every file whose path is in the text.
const ollama = "ollama:"

func ollamaTool(model string) Tool {
	return Tool{ID: ollama + model, Name: "Ollama · " + model,
		args: []string{"ollama", "run", model, "--hidethinking", "--nowordwrap"}}
}

// Found is the known tools this computer has, each followed by its accounts.
func Found() []Tool {
	var out []Tool
	more := accounts()
	for _, t := range known {
		if _, err := exec.LookPath(t.args[0]); err == nil {
			out = append(out, t)
			for _, a := range more {
				if strings.HasPrefix(a.ID, janusID+t.ID+":") {
					out = append(out, a)
				}
			}
		}
	}
	if _, err := exec.LookPath("ollama"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		list, _ := exec.CommandContext(ctx, "ollama", "list").Output()
		for i, line := range strings.Split(string(list), "\n") {
			if f := strings.Fields(line); i > 0 && len(f) > 0 { // below NAME ID SIZE
				out = append(out, ollamaTool(f[0]))
			}
		}
	}
	return out
}

// Own is the person's own command, as typed. No shell runs it.
func Own(command string) (Tool, error) {
	args := split(command)
	if len(args) == 0 {
		return Tool{}, core.Fail("ai-no-command")
	}
	name := strings.TrimSuffix(filepath.Base(args[0]), ".exe")
	return Tool{Name: name, Command: strings.TrimSpace(command), args: args}, nil
}

// Check is an error when there is no such program here.
func (t Tool) Check() error {
	_, err := t.program()
	return err
}

func (t Tool) program() (string, error) {
	path, err := exec.LookPath(t.args[0])
	if err == nil {
		path, err = filepath.Abs(path)
	}
	if err != nil {
		return "", core.Fail("ai-not-found", "tool", t.args[0])
	}
	return path, nil
}

func byID(id string) (Tool, bool) {
	if strings.HasPrefix(id, janusID) { // accounts come and go
		for _, t := range accounts() {
			if t.ID == id {
				return t, true
			}
		}
		return Tool{}, false
	}
	if model, ok := strings.CutPrefix(id, ollama); ok && model != "" {
		return ollamaTool(model), true
	}
	for _, t := range known {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// Is reports whether both are the same tool.
func (t Tool) Is(o Tool) bool { return t.ID == o.ID && t.Command == o.Command }

// split takes a command apart at spaces outside quotes. A backslash is an
// ordinary character: Windows paths have them.
func split(command string) []string {
	var out []string
	var word strings.Builder
	var quote rune
	started := false
	for _, r := range command {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, started = r, true
		case r == ' ' || r == '\t':
			if started {
				out = append(out, word.String())
			}
			word.Reset()
			started = false
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if started {
		out = append(out, word.String())
	}
	return out
}

const mostOutput = 4 << 20

// capped keeps the start of what is written and drops the rest.
type capped struct{ bytes.Buffer }

func (c *capped) Write(b []byte) (int, error) {
	if room := mostOutput - c.Len(); room > 0 {
		c.Buffer.Write(b[:min(room, len(b))])
	}
	return len(b), nil
}

// run gives the tool the request, in an empty folder and without a terminal it
// could ask something on, and returns what it says.
func (t Tool) run(ctx context.Context, request string) (string, error) {
	path, err := t.program()
	if err != nil {
		return "", err
	}
	empty, err := os.MkdirTemp("", "lsgr-ai-")
	if err != nil {
		return "", core.Fail("ai-failed", "tool", t.Name, "reason", err.Error())
	}
	defer os.RemoveAll(empty)
	cmd := exec.CommandContext(ctx, path, t.args[1:]...)
	var out, errs capped
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = empty, strings.NewReader(request), &out, &errs
	cmd.WaitDelay = 2 * time.Second
	alone(cmd)
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		reason := lastLine(errs.String())
		if reason == "" {
			reason = lastLine(out.String())
		}
		if reason == "" {
			reason = err.Error()
		}
		return "", core.Fail("ai-failed", "tool", t.Name, "reason", reason)
	}
	return out.String(), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
