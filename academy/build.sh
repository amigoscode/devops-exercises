#!/usr/bin/env bash
# Builds the amigos binary with every course inside it.
#
#   academy/build.sh                 this machine  -> dist/amigos
#   academy/build.sh --content-only  only refresh academy/content (GoReleaser's hook)
#
# Release builds (all OSes) are made by GoReleaser from .goreleaser.yaml, which runs
# this script with --content-only first. Only files tracked by git are packed, so a
# section still being written (untracked) never ships by accident.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="$ROOT/academy/content"

# The tracks are the top-level folders holding numbered course folders.
tracks=()
for d in "$ROOT"/*/; do
  name="$(basename "$d")"
  case "$name" in academy|scripts|my-journey|.*) continue ;; esac
  compgen -G "$d[0-9][0-9]-*/" >/dev/null && tracks+=("$name")
done
[ ${#tracks[@]} -gt 0 ] || { echo "No tracks found in $ROOT" >&2; exit 1; }

find "$DEST" -mindepth 1 ! -name .keep -delete 2>/dev/null || true
mkdir -p "$DEST"
# git ls-files: committed and staged files only - never sandbox/ work, .DS_Store or drafts.
(cd "$ROOT" && git ls-files -z -- "${tracks[@]}" | while IFS= read -r -d '' f; do
  [ -f "$f" ] || continue
  case "$f" in */sandbox/*) continue ;; esac
  mkdir -p "$DEST/$(dirname "$f")"
  cp -p "$f" "$DEST/$f"
done)
echo "Packed $(find "$DEST" -type f ! -name .keep | wc -l | tr -d ' ') files from: ${tracks[*]}"

[ "${1:-}" = "--content-only" ] && exit 0

VERSION="${VERSION:-$(cd "$ROOT" && git describe --tags --always --dirty 2>/dev/null || echo dev)}"
COMMIT="$(cd "$ROOT" && git rev-parse --short HEAD 2>/dev/null || echo none)"
mkdir -p "$ROOT/dist"
EXE="amigos$(cd "$ROOT/academy" && go env GOEXE)"   # amigos.exe on Windows
(cd "$ROOT/academy" && CGO_ENABLED=0 go build -tags embedcontent -trimpath \
  -ldflags "-s -w -X main.version=${VERSION#v} -X main.commit=$COMMIT" -o "$ROOT/dist/$EXE" .)
echo "Built dist/$EXE ($VERSION)"
