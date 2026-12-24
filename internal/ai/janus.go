package ai

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

// Janus keeps several accounts of the same AI tool apart. Where it is installed,
// each account is a tool of its own here. Only its documented commands are used,
// `janus list --json` and `janus run NAME`, and nothing needs it.
const janus = "janus"

const janusID = janus + ":" // janus:PROVIDER:NAME

// accounts is what Janus has that Foruli knows how to ask, or nothing.
func accounts() []Tool {
	path, err := exec.LookPath(janus)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "list", "--json")
	cmd.WaitDelay = time.Second
	alone(cmd)
	list, err := cmd.Output()
	if err != nil {
		return nil
	}
	return readAccounts(list)
}

func readAccounts(list []byte) []Tool {
	var found []struct{ Source, Name, Label, Provider, State string }
	if json.Unmarshal(list, &found) != nil {
		return nil
	}
	var out []Tool
	for _, a := range found {
		// What is not Janus's own is the usual account, which Found has anyway.
		if a.Source != janus || a.State != "ready" || a.Name == "" {
			continue
		}
		for _, t := range known {
			if t.ID != a.Provider {
				continue
			}
			if _, err := exec.LookPath(t.args[0]); err != nil {
				continue // the account is there, its program is not
			}
			label := strings.TrimSpace(a.Label)
			if label == "" {
				label = a.Name
			}
			out = append(out, Tool{
				ID: janusID + a.Provider + ":" + a.Name, Name: t.Name + " · " + label, TextOnly: t.TextOnly,
				args: append([]string{janus, "run", a.Name}, t.args[1:]...),
			})
		}
	}
	return out
}
