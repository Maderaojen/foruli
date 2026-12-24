# Foruli

English | [繁體中文](README.zh-TW.md)

Group the folders in your terminal without moving them. The command is `lsgr`,
for *ls, grouped*; *foruli* is Latin for bookshelves.

Try it on a made-up folder:

```sh
mkdir ~/demo && cd ~/demo
mkdir shop-api shop-web billing dotfiles scripts
touch logo.png notes.md todo.txt
lsgr
```

```text
~/demo

shop
  shop-api/   shop-web/

ungrouped
  billing/   dotfiles/   scripts/

images
  logo.png

documents
  notes.md   todo.txt
```

Folders that share the start of their name are a group already, and files are
grouped by type. You decide about the rest:

```sh
lsgr add shop billing
lsgr add tools dotfiles scripts
lsgr
```

```text
Added billing to shop
Added dotfiles, scripts to tools
~/demo

shop
  billing/   shop-api/   shop-web/

tools
  dotfiles/   scripts/

images
  logo.png

documents
  notes.md   todo.txt
```

On your disk, `billing` is still where it was.

- **Nothing on disk moves.** Groups live in one file in your configuration
  folder, never in the folders you list.
- **Find it, look inside, go there.** `lsgr -i` searches as you type, shows what
  is in a folder or file next to the list, and Enter takes your shell there.
- **Pin what you use most.** Pins are at the top of their folder; the entries also
  stay in their groups.
- **Let your AI tool sort it.** Claude Code or another AI tool on your computer
  proposes groups. You see them first, and change them or say what you want
  different before you apply them.

## Install

Linux and macOS:

```sh
curl -fsSL https://github.com/Maderaojen/foruli/releases/latest/download/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://github.com/Maderaojen/foruli/releases/latest/download/install.ps1 | iex
```

This downloads one program, checks its checksum and puts it in `~/.local/bin`, on
Windows in `%LOCALAPPDATA%\Programs\foruli`. It needs no administrator rights. If
that folder is not on your PATH, it shows the line to add; on Windows it adds the
folder itself. You can read [install.sh](install.sh) and
[install.ps1](install.ps1) first.

There are versions for 64-bit Intel, AMD and ARM processors. Foruli is made on
Linux and has been tried on Windows 11. On macOS only the automated tests have run,
as they do for every change on all three: if something is wrong, please
[say so](https://github.com/Maderaojen/foruli/issues).

**Update:** run the same line again. It leaves your groups as they are.

**With Go** 1.26 or later instead, which puts `lsgr` in Go's own `bin` folder:

```sh
go install github.com/Maderaojen/foruli/cmd/lsgr@latest
```

### Uninstall

1. If Foruli set up your shell, take out its line, the one with `lsgr shell`, and
   the comment above it. It is in `~/.bashrc`, `~/.zshrc` or, for bash on macOS,
   `~/.bash_profile` (or the `~/.bash_login` or `~/.profile` you had). For fish,
   delete `~/.config/fish/conf.d/lsgr.fish`; for PowerShell, look in `$PROFILE`.
2. `lsgr config` shows where your groups are. Delete that folder,
   `~/.config/foruli` or on Windows `%APPDATA%\foruli`, if you do not want to keep
   them.
3. Delete the program: `~/.local/bin/lsgr`, or on Windows the folder
   `%LOCALAPPDATA%\Programs\foruli`, which you can also take out of your PATH.

## Use

```sh
lsgr                         # this folder
lsgr -i                      # choose, search, preview and group with the keyboard
lsgr ~/projects              # another folder
lsgr -d                      # folders only
lsgr -g                      # only the groups and their sizes
lsgr -f shop                 # one group, one entry per line
lsgr --json                  # for scripts

lsgr add shop billing        # put billing in the group shop
lsgr rm billing              # take it out again; it stays out
lsgr suggest                 # proposes groups and asks before saving each one
lsgr suggest --ai            # an AI tool on your computer proposes them
```

`lsgr --help` lists everything. An entry is in one group at most. Groups apply to
the folder you made them in, not to the folders inside it.

## The interactive view

The first time you press Enter on a folder in `lsgr -i`, Foruli offers to set up
your shell (bash, zsh or fish) by adding a line to its startup file. From then on
Enter takes you there. In the terminal you did this in, Foruli starts a new shell
inside the old one, so closing it takes `exit` twice; terminals you open later need only one.

`lsgr setup` adds the same line; for PowerShell it prints the line to add. Without
the setup, `lsgr -i` prints the `cd` command.

| Key | |
|---|---|
| any text | search names and groups; `api\|web` finds either, `.` hidden entries |
| ↑ ↓ | move |
| → ← | look inside a folder, return to the one it is in; open and close a group |
| Enter | go to the folder, or look at the file, here in the terminal |
| Space | mark an entry; on a heading, its whole group |
| Ctrl+A | mark everything on the list |
| Enter, with marks | move them: to a group, a new one, or no group |
| Enter, on a group | rename or dissolve it |
| Shift+↑ Shift+↓ | pin at the top, unpin; on a group, change the order |
| * | group with AI what is marked, or else what has no group |
| Ctrl+Z | undo, including changes from the last time you used `lsgr -i` |
| ? | every key |
| Tab | preview beside the list, below it, or off |
| Ctrl+R | read the folder and its groups again |
| Esc | clear the search, then the marks, then leave |

Marks stay when the search changes, so you can collect entries from several
searches.

## Grouping with AI

Press `*` in `lsgr -i`. Foruli lists the AI tools it finds on your computer: Claude
Code, Codex, Copilot CLI, Gemini CLI, Ollama and llm. Any other command works too
if it reads text on standard input and writes its answer.

**So far this has only been tried with Claude Code.** The other tools are started
as their documentation says. If one does not work, please
[say so](https://github.com/Maderaojen/foruli/issues).

- **You see it first.** The proposal is shown as a preview, with `+` at what
  changes. Move entries with the usual keys, or press `*` again and type what to
  change. Nothing is saved until you apply it, and one Ctrl+Z takes it all back.
- **Foruli itself changes only groups.** The tool gets text and answers with text.
  From the answer Foruli takes only which group each entry belongs in.
- **You decide what it may know.** Foruli asks once for each folder and tool. It
  then sends the name of this folder, what you type, the names of the entries to
  group and of your groups and what is in them. Of each folder to group it also
  sends its README's first paragraph, the description in a file such as
  `package.json`, and the names directly inside it. Hidden entries are never sent.
  Inside those folders, what is named like a password or key is left out; but an
  entry you group is sent by name, even if it is called `passwords.txt`. Your
  permissions are in `ai.toml`, beside the groups; press `*` to find the choice that
  withdraws one.
- **What the tool itself can do** depends on the tool. Claude Code is started
  without its own tools. Codex, Copilot CLI and Gemini CLI are asked not to change
  anything, but they, Ollama and a command of your own may be able to open other
  files. The first question says so.

Do you have several accounts for Claude Code, Codex or Copilot CLI, such as one for
work and one of your own?
[Tessera Janus](https://github.com/Maderaojen/tessera-janus) (command `janus`)
keeps them apart. Where it is installed, Foruli lists its accounts by itself, and
you choose which one groups a folder. Foruli does not need it.

## Settings

Groups and settings are in one file, `groups.toml`; `lsgr config` shows where it is.
You never have to open it, but there you can turn automatic grouping off, add file
types or choose the language. The [example](examples/groups.toml) explains every
setting. Your comments in the file are kept when `lsgr add` changes it.

Foruli speaks English and Traditional Chinese (臺灣繁體中文) and follows your
system's language.

## Other tools by the same maker

- [Tessera Janus](https://github.com/Maderaojen/tessera-janus): several accounts of Claude Code, Codex or Copilot CLI
  side by side on one computer.
- [Tessera Hestia](https://github.com/Maderaojen/tessera-hestia): use the AI tools in
  your computer's terminal from your phone.
- [specula](https://github.com/Maderaojen/specula): looks at files in the terminal:
  text, pictures, PDF, Office documents, archives.
- [instrumenta](https://github.com/Maderaojen/instrumenta): looks after USB drives on
  Linux: mount, check, back up, format, and make one that installs an operating system.

Foruli's previews are made with specula.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). What changed in each version is in
[CHANGELOG.md](CHANGELOG.md); how to report a security problem in
[SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE).
