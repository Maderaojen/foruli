#!/bin/sh
# Installs or updates Foruli (the command lsgr) on Linux and macOS:
#
#   curl -fsSL https://github.com/Maderaojen/foruli/releases/latest/download/install.sh | sh
#
# FORULI_BIN_DIR   where to put lsgr, instead of ~/.local/bin
# FORULI_VERSION   a version such as 0.12.0, instead of the latest
# FORULI_BASE_URL  only for tests: replaces https://github.com/Maderaojen/foruli/releases
#
# Everything is in a function that the last line calls: a download that was cut
# off runs nothing.

foruli_install() {
  set -eu
  temporary=
  trap 'if [ -n "$temporary" ]; then rm -rf "$temporary"; fi' EXIT
  trap 'exit 1' HUP INT TERM

  say() { printf '%s\n' "$@"; }
  stop() {
    printf 'Foruli was not installed: %s\n' "$1" >&2
    shift
    if [ $# -gt 0 ]; then printf '%s\n' "$@" >&2; fi
    exit 1
  }

  system="$(uname -s)"
  case "$system" in
    Linux) system=linux ;;
    Darwin) system=darwin ;;
    MINGW* | MSYS* | CYGWIN*)
      stop "on Windows, run this in PowerShell:" \
        "  irm https://github.com/Maderaojen/foruli/releases/latest/download/install.ps1 | iex" ;;
    *) stop "there is no version for $system, only for Linux, macOS and Windows." ;;
  esac
  processor="$(uname -m)"
  case "$processor" in
    x86_64 | amd64) processor=amd64 ;;
    aarch64 | arm64) processor=arm64 ;;
    *) stop "there is no version for $processor processors, only for amd64 (x86_64) and arm64." ;;
  esac
  # A terminal that Rosetta translates calls an Apple processor x86_64.
  if [ "$system" = darwin ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
    processor=arm64
  fi

  command -v curl >/dev/null 2>&1 || stop "it needs curl. Install curl and try again."
  if command -v sha256sum >/dev/null 2>&1; then
    checksum() { sha256sum <"$1"; }
  elif command -v shasum >/dev/null 2>&1; then
    checksum() { shasum -a 256 <"$1"; }
  else
    stop "it needs sha256sum or shasum to check the download. Install one and try again."
  fi

  folder="${FORULI_BIN_DIR:-}"
  if [ -z "$folder" ]; then
    [ -n "${HOME:-}" ] || stop "HOME is not set. Set FORULI_BIN_DIR to the folder for lsgr."
    folder="$HOME/.local/bin"
  fi
  case "$folder" in
    /*) ;;
    *) folder="$PWD/$folder" ;;
  esac
  target="$folder/lsgr"

  did=Installed
  elsewhere="Or install to another folder: put FORULI_BIN_DIR=/that/folder before sh."
  if [ -L "$target" ]; then
    stop "$target is a link, so another tool manages it." \
      "Update lsgr with that tool, or remove the link and run this again." "$elsewhere"
  elif [ -e "$target" ]; then
    # Every lsgr has the address of its source code in it.
    if ! [ -f "$target" ] || ! LC_ALL=C grep -q 'github\.com/Maderaojen/foruli' "$target"; then
      stop "$target is there already and is not Foruli." \
        "Move it away and run this again." "$elsewhere"
    fi
    did=Updated
  fi

  base="${FORULI_BASE_URL:-https://github.com/Maderaojen/foruli/releases}"
  if [ -n "${FORULI_VERSION:-}" ]; then
    from="$base/download/v${FORULI_VERSION#v}"
  else
    from="$base/latest/download"
  fi
  name="lsgr-$system-$processor"

  mkdir -p "$folder" || stop "the folder $folder cannot be made." "$elsewhere"
  # Beside the target, so that the last step is one rename.
  temporary="$(mktemp -d "$folder/.foruli-install.XXXXXX")" || stop "$folder cannot be written to." "$elsewhere"
  say "Downloading $name"
  for file in SHA256SUMS "$name"; do
    curl -fsSL --retry 2 -o "$temporary/$file" "$from/$file" ||
      stop "$from/$file could not be downloaded."
  done

  wanted="$(awk -v name="$name" '$2 == name || $2 == "*" name { print $1; exit }' "$temporary/SHA256SUMS")"
  [ -n "$wanted" ] || stop "SHA256SUMS does not list $name, so the download cannot be checked."
  got="$(checksum "$temporary/$name")"
  [ "${got%% *}" = "$wanted" ] ||
    stop "the checksum of the download is wrong. Nothing was changed; try again later."

  chmod 755 "$temporary/$name"
  version="$("$temporary/$name" --version)" || stop "the downloaded program does not run on this computer."
  mv -f "$temporary/$name" "$target" || stop "$target cannot be written."
  say "$did $version: $target"

  case ":$PATH:" in
    *":$folder:"*)
      first="$(command -v lsgr || true)"
      if [ -n "$first" ] && [ "$first" != "$target" ]; then
        say "" "Your shell finds another lsgr first: $first"
      fi ;;
    *)
      case "${SHELL:-}" in
        */fish) say "" "$folder is not on your PATH. Run this once:" "  fish_add_path \"$folder\"" ;;
        *)
          startup="your shell's startup file"
          case "$system ${SHELL:-}" in
            *" "*/zsh) startup="~/.zshrc" ;;
            linux" "*/bash) startup="~/.bashrc" ;;
            darwin" "*/bash) startup="~/.bash_profile" ;;
          esac
          say "" "$folder is not on your PATH. Add this line to $startup and open a new terminal:" \
            "  export PATH=\"$folder:\$PATH\"" ;;
      esac ;;
  esac
  say "" "Next: run lsgr in a folder with many folders, or lsgr -i to search and group them."
}

foruli_install
