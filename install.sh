#!/bin/sh
# Installs the amigos command (Amigoscode Academy) on macOS, Linux and WSL.
#
#   curl -fsSL https://raw.githubusercontent.com/amigoscode/devops-exercises/main/install.sh | sh
#
# It downloads the latest release for your machine from GitHub, checks it against the
# release's checksums, and installs `amigos` so it works in every terminal:
#   - in /usr/local/bin if you can write there, otherwise in ~/.local/bin
#   - if that folder is not on your PATH yet, it is added to your shell's startup file
#     (~/.zshrc, ~/.bashrc, fish's config). AMIGOS_NO_MODIFY_PATH=1 skips that.
# If tmux is missing it offers to install it (brew, apt or dnf), so sandboxes open
# side by side with their questions. AMIGOS_INSTALL_DIR picks the folder yourself. Run it again any time to update - or
# just run `amigos update`.
set -eu

REPO="amigoscode/devops-exercises"
BASE="${AMIGOS_DOWNLOAD_BASE:-https://github.com/$REPO/releases/latest/download}"
if [ -n "${AMIGOS_INSTALL_DIR:-}" ]; then
  DEST="$AMIGOS_INSTALL_DIR"
elif [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
  DEST=/usr/local/bin
else
  DEST="$HOME/.local/bin"
fi

say()  { printf '%s\n' "$*"; }
fail() { printf 'amigos install: %s\n' "$*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux)  os=linux ;;
  MINGW*|MSYS*|CYGWIN*) fail "on Windows, run this in PowerShell instead:  irm https://raw.githubusercontent.com/$REPO/main/install.ps1 | iex" ;;
  *) fail "unsupported system: $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported processor: $(uname -m)" ;;
esac
asset="amigos_${os}_${arch}.tar.gz"

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q "$1" -O "$2"; }
else
  fail "needs curl or wget"
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | cut -d' ' -f1; }
else
  sha() { shasum -a 256 "$1" | cut -d' ' -f1; }
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading amigos for $os/$arch ..."
fetch "$BASE/$asset" "$tmp/$asset" || fail "could not download $BASE/$asset"
fetch "$BASE/checksums.txt" "$tmp/checksums.txt" || fail "could not download the checksums"
want="$(grep -E "[ *]$asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
[ -n "$want" ] || fail "$asset is not in the release's checksums"
[ "$(sha "$tmp/$asset")" = "$want" ] || fail "the download does not match its checksum - not installing it"

tar -xzf "$tmp/$asset" -C "$tmp" amigos
mkdir -p "$DEST"
# Replace by rename, so a running amigos is never overwritten in place.
cp "$tmp/amigos" "$DEST/.amigos.new"
chmod 755 "$DEST/.amigos.new"
mv -f "$DEST/.amigos.new" "$DEST/amigos"
# macOS: a binary fetched by curl is not quarantined, but clear it in case.
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$DEST/amigos" 2>/dev/null || true

say ""
say "Installed: $DEST/amigos ($("$DEST/amigos" version))"

# Make sure every new terminal finds it.
case ":$PATH:" in
  *":$DEST:"*) on_path=yes ;;
  *) on_path=no ;;
esac
if [ "$on_path" = no ] && [ "${AMIGOS_NO_MODIFY_PATH:-}" != 1 ]; then
  marker="# added by the amigos installer"
  case "${SHELL:-}" in
    */zsh)  rc="${ZDOTDIR:-$HOME}/.zshrc"; line="export PATH=\"$DEST:\$PATH\"" ;;
    */bash) rc="$HOME/.bashrc"; [ "$os" = darwin ] && rc="$HOME/.bash_profile"; line="export PATH=\"$DEST:\$PATH\"" ;;
    */fish) rc="$HOME/.config/fish/config.fish"; line="fish_add_path -g $DEST" ;;
    *)      rc="$HOME/.profile"; line="export PATH=\"$DEST:\$PATH\"" ;;
  esac
  mkdir -p "$(dirname "$rc")"
  if ! grep -qsF "$marker" "$rc"; then
    printf '\n%s\n%s\n' "$marker" "$line" >> "$rc"
  fi
  say "Added $DEST to your PATH in $rc."
  say "Open a new terminal (or run: export PATH=\"$DEST:\$PATH\") and amigos works everywhere."
elif [ "$on_path" = no ]; then
  say "$DEST is not on your PATH - add it to use amigos from anywhere."
fi
say ""
# Sandboxes open side by side with their questions when tmux is installed, and
# macOS doesn't ship it - offer to install it. AMIGOS_NO_TMUX=1 skips the question.
offer_tmux() {
  command -v tmux >/dev/null 2>&1 && return 0
  [ "${AMIGOS_NO_TMUX:-}" = 1 ] && return 0
  sudo=""
  [ "$(id -u)" != 0 ] && sudo="sudo "
  brew=""
  for b in brew /opt/homebrew/bin/brew /usr/local/bin/brew /home/linuxbrew/.linuxbrew/bin/brew; do
    if command -v "$b" >/dev/null 2>&1; then brew="$b"; break; fi
  done
  if [ -n "$brew" ]; then
    how="brew install tmux"; run="\"$brew\" install tmux"
  elif command -v apt-get >/dev/null 2>&1; then
    how="${sudo}apt install tmux"; run="${sudo}apt-get update -qq && ${sudo}apt-get install -y -qq tmux"
  elif command -v dnf >/dev/null 2>&1; then
    how="${sudo}dnf install tmux"; run="${sudo}dnf install -y -q tmux"
  else
    say "Tip: install tmux and your questions stay beside your terminal while you work."
    say ""
    return 0
  fi
  if ! (: </dev/tty) 2>/dev/null; then
    say "Tip: $how - and your questions stay beside your terminal while you work."
    say ""
    return 0
  fi
  printf 'Install tmux too, so your questions stay beside your terminal while you work? (%s) [Y/n] ' "$how"
  answer=""
  read -r answer </dev/tty || answer=n
  case "$answer" in
    n|N|no|NO) say "Skipped. Install it any time: $how"; say ""; return 0 ;;
  esac
  if sh -c "$run"; then
    say "tmux installed."
  else
    say "Could not install tmux - try it yourself: $how"
  fi
  say ""
}
offer_tmux

say "Next:"
say "  amigos doctor      check Docker and your setup"
say "  amigos             open the Academy"
say "  amigos help        every command"
