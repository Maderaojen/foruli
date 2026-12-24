# Foruli

The product is called Foruli, its command `lsgr` (owner, 2026-12-24). Text about
the product uses the name, text about what to type uses the command.

A command-line tool for everyone, not for one person's computers. Design and
decisions: `docs/design.md`.

- This repository becomes public: its history was cleaned for that on 2026-12-24. No personal paths, host names or private
  addresses in files, commits or pull requests. Commit with the noreply address;
  set it in a fresh clone (`git config user.email`). `scripts/check-private.sh`
  finds home folders and e-mail addresses, not host names.
- `internal/core` never prints and knows no terminal. Texts are in `locales/`, the
  same keys in every language.
- `scripts/check.sh` before every pull request.
- The two READMEs say the same; their first examples are run by a test. A new
  version is a new `VERSION` and a part of `CHANGELOG.md`, written for users.
- The workflows run on machines GitHub hosts, with a read-only token: this is a public
  repository, and pull requests come from anybody. `pr.yml` is written by hand.
- To release: merge the new `VERSION` and its part of `CHANGELOG.md`, then push the tag
  `v` + that version. `release.yml` does the rest.
- Looking at files (previews, the pager, pictures) is
  [specula](https://github.com/Maderaojen/specula), shared with instrumenta.
  Do not build it here.
- Changes to `groups.toml` or the JSON output stay compatible, or raise their
  `version` and migrate.
