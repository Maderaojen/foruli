# Design

## Boundaries

```text
foruli/
├── cmd/lsgr/           the command; its tests run it on temporary folders, and the
│                       examples of the READMEs in a terminal
├── install.sh          for Linux and macOS; install.ps1 for Windows
├── VERSION
├── examples/groups.toml
├── locales/            en, zh-TW: every text a person reads
├── scripts/            check, build, the files of a release, the test of the installers
└── internal/
    ├── core/           no printing, no terminal
    │   ├── config.go   groups.toml: load, validate
    │   ├── store.go    changes to groups.toml: lock, re-read, edit, compare
    │   ├── scopetext.go  the editor: changes lines, keeps the others
    │   ├── writefile.go  replaces a file, all of it or nothing
    │   ├── scope.go    the same changes to what was read, to check the text against
    │   ├── arrange.go  many entries to their groups in one write
    │   ├── takeout.go  rm: what has to be recorded so an entry stays out
    │   ├── scan.go     one folder's entries; unreadable ones are kept and marked
    │   ├── about.go    what a README says a folder is, in one line
    │   ├── resolve.go  entries + config -> groups; does not touch the folder
    │   ├── show.go     what one sees of a folder, for cli and tui
    │   ├── pins.go     the pins as a group
    │   ├── paths.go    where the file is; one folder or entry in several spellings
    │   └── suggest.go  proposes groups; never writes
    ├── columns/        names next to each other, for cli and tui
    ├── text/           looks texts up in locales/; what a typed group name means
    ├── cli/            arguments, text and JSON output, the shell functions
    ├── ai/             asks an AI tool for groups; what it may know, and permissions
    └── tui/            lsgr -i: tui.go keys and state, groups.go changes to groups,
                        assist.go AI, screen.go drawing, preview.go and inside.go
                        the preview, typing.go text, history.go undo
```

`cli` and `tui` depend on `core`, never the other way round. Changes to the file go
through `core.Store` only.

Looking at files is [specula](https://github.com/Maderaojen/specula), a module
shared with instrumenta. That is why lsgr is written in Go: 0.1 was in Rust and
could not share it.

## Which group an entry gets

An entry is in exactly one group. The first match wins:

1. the scope's `ungrouped` list: skips 2 to 4
2. the scope's `groups`
3. `global.groups`
4. the prefix rule (folders only)
5. files: the group of their type
6. ungrouped

- A pin (`pinned`, per scope) is a shortcut, not a place: the entry stays in its
  group, is counted once, and a search finds it once. Pinned hidden entries always
  show.
- A scope applies to exactly its folder, not to folders inside it. Paths are
  compared after expanding `~` and resolving symbolic links.
- A prefix group with the same name as a configured group joins it.
- Folding runs first: `app-worktrees` becomes a note on `app` only if `app` is
  in the same folder; a fold of a fold goes to the first. A folder that is
  configured by name, also for every folder, is never folded.
- A prefix group with the name of a file type shares its heading with those files.
  They are not in the group, so they cannot be taken out of it.
- Groups appear in the order they are written, then prefix groups by name, then
  ungrouped, then file types.
- File types are built in (images, documents, ...) and can be replaced or added
  under `[files.types]`. An extension listed there leaves the built-in type that
  had it. Types, not one group per extension: a project folder often has ten
  extensions with one file each.
- Two scopes for one folder, or one entry in two groups of one scope, is a
  configuration error that names both places.

## Changes

- `add` and `rm` write to the current folder's scope, creating it if needed.
- `add` moves an entry that is already in another group of the scope.
- `rm` takes the entry out and it stays out: if a lower rule would still group
  it, it is recorded under `ungrouped`. A file goes back to its type.
- Only the lines of a list that changes are rewritten. A write takes a lock, reads the file
  again, writes a temporary file beside it and renames it. If the configuration
  file is a symbolic link, its target is replaced, not the link.
- Every change is made twice, to the text and to what the text means. When the new
  text does not mean exactly that, nothing is written (`config-shape`): the editor
  works on lines and cannot know every way to write TOML.
- A file with a newer `version` is never written.
- Settings are in a folder with the product's name, `foruli`; `lsgr` is only what
  one types (owner, 2026-12-24). Until 0.10 it was `lsgr`: the whole folder is
  renamed at the first start, never merged with one that is there already.

## Missing entries

Only names in the current folder's scope can be missing. Names under
`global.groups` are absent from most folders and are not reported.

## Commands

| Command | Result |
|---|---|
| `lsgr [PATH]` | entries under group headings |
| `lsgr -g` | groups and counts |
| `lsgr -f GROUP` | one group's entries, one per line |
| `lsgr --json` | JSON with its own `version` |
| `lsgr -d` | folders only |
| `lsgr -a`, `--show-missing` | include hidden or missing entries |
| `lsgr add GROUP ITEM...`, `lsgr rm ITEM...` | change this folder's groups |
| `lsgr suggest` | propose groups, write only after confirmation |
| `lsgr suggest --ai` | the interactive view, at grouping with AI |
| `lsgr config` | where the file is |
| `lsgr -i` | the interactive view |
| `lsgr setup`, `lsgr shell NAME` | let Enter in `lsgr -i` take the shell to a folder |

A folder called `add` is listed with `lsgr ./add`. Output that is not a terminal
has no colour. Control characters in names are shown escaped.

## The interactive view

- A program cannot change its shell's folder. `lsgr shell NAME` prints a function
  that gives lsgr a temporary file in `LSGR_CD_FILE`; Enter writes the folder
  there and the function goes to it. Standard output stays free for `lsgr --json`.
- Without that function, Enter offers to add it. A terminal that was already open
  does not have it, so there lsgr is replaced by a new shell in the folder.
- "Not now" to that offer is kept in `view.toml`, beside `groups.toml`. Deleting the
  file brings the question back; Esc is no answer.
- The preview is made in the background, 40 ms after the cursor stops, and
  dropped when the cursor moves on.
- A folder's preview has the groups one sees after going in, under the first
  paragraph of its README. The whole README there was too much to take in at
  once; it is one Enter away inside.
- There are no modes: typing always searches, and everything else acts on the
  marked entries, or on the one under the cursor. A command mode was tried in 0.6
  and taken out: it only had second ways to do the same things. Ctrl keys are
  avoided because editors with a terminal inside take them; Ctrl+A has Space on a
  heading as its other way.
- The last line only ever has the keys that apply.
- The terminal's cursor is put where text goes (`output` in typing.go), because
  input methods compose there.
- Undo puts the whole text of `groups.toml` back, and only when nothing else has
  changed the file since: a change made elsewhere ends the history before it, and
  that of another session is never overwritten by an undo that fails. Closing the
  pins is no step of its own.
- Choosing a group and the offer to set up the shell are dialogs: both are
  decisions one stops for.
- A question that does not fit the window scrolls, its buttons stay in sight, and no
  is chosen at first: Enter never agrees to something that was not shown.
- The preview can be beside the list or below it (Tab). Which one becomes the
  default is still to be decided by trying both.
- After putting an entry in a group the cursor goes to the next one, so a long
  list can be sorted from top to bottom.

Left out: a `.lsgroups` file inside folders. It would put files into the folders
lsgr promises not to touch, and a cloned repository could change what you see.

## Grouping with AI

- `internal/ai` turns a request into text, runs a command and reads group names
  from what it says. Known tools are only ready-made argument lists; a person's own
  command is equal to them. No shell runs it, it gets an empty working folder and
  no terminal, and cancelling ends everything it started.
- The answer is not trusted: only ids of entries that were asked about count, each
  once, and group names lose control characters. READMEs could try to instruct the
  tool, so the most they can reach is a strange proposal in the preview.
- The scope is what is marked, or else what has no group. That is why there is no
  "group everything again": Ctrl+A does that. Entries taken out on purpose
  (`ungrouped`) are not in it unless they are marked.
- Every request is complete: the entries, their groups as they are in the draft now
  (so changes made by hand count) and all wishes so far. No tool has to keep a
  conversation.
- A proposal is a draft: a copy of `groups.toml` in a temporary folder that the
  view uses as its file. All keys that change groups therefore work on it. Applying
  replaces the real file in one step, and only if nothing else changed it.
- Permission (owner, 2026-12-24: ask, but never a second time) is per folder and
  tool, in `ai.toml`. `Reads` in the code is raised when more is sent than before,
  and everyone is asked again.
- What is hidden, or named like a password or key, is left out by where it really
  is: a cloned repository can have a README.md that is a link to `.git/config`.
  Only the folder's own name is sent, not its path.
- A permission is compared by its written path, never followed: a folder replaced
  by a link does not give its permission away.
- Undo steps are kept in `undo.json`, the last 20, so that Ctrl+Z works after
  leaving. They are dropped when the file was changed since.
- Janus, which keeps several accounts of one AI tool apart, is used where it is
  installed: each account is one more tool, with its own permission. Foruli reads
  `janus list --json` and starts `janus run NAME`; how to ask stays here. Without
  Janus nothing changes. An account that is gone is never replaced by another
  without asking.
- Janus is suggested, never required (owner, 2026-12-24). The suggestion belongs in
  the dialog that chooses a tool and in the README. The README has it; the dialog gets
  it once Janus can be downloaded by everyone; until then it would lead nowhere.
- Antigravity CLI is left out: it has no documented way to take a request on
  standard input, and hangs without a terminal were reported.
- The arguments for Codex, Copilot CLI, Gemini CLI, Ollama and llm follow their documentation
  of 2026-12-24 and were not run; Claude Code was.

## Installing

- A release has the program for each system, `SHA256SUMS` and both install scripts;
  `scripts/release.sh` makes them all. The scripts are downloaded from the release, so
  they belong to the version they install.
- No administrator rights, one file, no edits to startup files on Linux and macOS. On
  Windows PATH is a setting and not a file, so there the script changes it.
- The checksum finds broken downloads. It does not protect from someone who can change
  the release: the list is in the same place.
- Only a file with the address of this repository in it is replaced. Running it to ask
  for its version would run a program nobody knows. A link is left alone, because the
  tool that made it would lose track.

## Later: changing real files

The owner intends to add renaming files and folders, moving them to another path,
deleting them and the like (2026-12-24). Not now, only written down. What it has to settle first:

- Foruli says that nothing on disk moves. README and `about` have to change with it,
  and moving to a group and moving on disk need names nobody confuses.
- Deleting goes to the system's trash, asks first, and says how much is inside.
- An entry that moves or gets another name is followed in `groups.toml`: groups,
  pins, and the scopes of the folder itself and those inside it.
- Undo now only covers the file; for moves it would have to cover the disk too.
- Marks can hold what a search hides now, so the question lists every entry.
