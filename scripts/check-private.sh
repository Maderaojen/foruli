#!/usr/bin/env bash
# This repository is public. Fails when a tracked file, or a commit that is not
# on main yet, has somebody's home folder or an e-mail address that is not a
# noreply one. It never prints what it found in full, because logs are public too.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

home='(/home/|/Users/|[A-Za-z]:\\+Users\\+)[A-Za-z0-9._-]+'
mail='[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}'
# noreply addresses, the name in SSH addresses of GitHub, and domains made for examples.
fine='^(noreply@.*|.*@users\.noreply\.github\.com|git@github\.com|.*@example\.(com|org|net))$'

# private says whether its input has something private.
private() {
  local text
  text="$(cat)"
  LC_ALL=C grep -qE "$home" <<<"$text" && return 0
  { LC_ALL=C grep -oE "$mail" <<<"$text" || true; } | LC_ALL=C grep -qvE "$fine"
}

bad=0
while IFS= read -r -d '' file; do
  [ -f "$file" ] && [ ! -L "$file" ] || continue
  while IFS=: read -r number line; do
    if private <<<"$line"; then
      echo "$file:$number has a home folder or an e-mail address" >&2
      bad=1
    fi
  done < <(LC_ALL=C grep -aonE "$home|$mail" "$file" || true)
done < <(git ls-files -z)

# A pull request on GitHub is checked as a merge that GitHub made: HEAD^2 is what was sent.
tip=HEAD
if [ "${GITHUB_EVENT_NAME:-}" = pull_request ] && git rev-parse -q --verify 'HEAD^2' >/dev/null; then tip='HEAD^2'; fi
if git rev-parse -q --verify origin/main >/dev/null; then
  commits="$(git rev-list "$tip" --not origin/main)"
else
  echo "There is no origin/main here: only the newest commit is checked for private data." >&2
  commits="$(git rev-parse "$tip")"
fi
# People from outside decide for themselves which address they show.
if [ "${FROM_FORK:-}" = true ]; then commits=; fi
for commit in $commits; do
  # What a commit adds stays in the history, also when a later one takes it out.
  if { git show -s --format='%an <%ae>%n%cn <%ce>%n%B' "$commit"
       git show --format= --unified=0 "$commit" | LC_ALL=C grep -a '^+' || true; } | private; then
    echo "Commit $commit has a home folder or an e-mail address in its author, committer, message or lines" >&2
    bad=1
  fi
done

if [ "$bad" != 0 ]; then
  echo "Use ~ or a made-up folder, and commit with your noreply address (git config user.email)." >&2
  exit 1
fi
