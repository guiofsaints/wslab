#!/usr/bin/env bash
# Install the WSLAB commit-msg and pre-push feedback hooks into THIS clone only.
# Never changes global Git configuration or core.hooksPath; an existing
# non-WSLAB hook is preserved as <name>.pre-wslab and chained.
set -euo pipefail
root="$(git rev-parse --show-toplevel)"
hooks="$(cd "$root" && git rev-parse --git-path hooks)"
[[ "$hooks" = /* ]] || hooks="$root/$hooks"
mkdir -p "$hooks"
for name in commit-msg pre-push; do
  src="$root/ops/conventions/hooks/$name" dst="$hooks/$name"
  if [[ -e "$dst" ]] && ! grep -q 'WSLAB .* hook (installed by `make hooks`)' "$dst"; then
    [[ -e "$dst.pre-wslab" ]] && { echo "error: $dst and $dst.pre-wslab both exist; resolve manually" >&2; exit 1; }
    mv "$dst" "$dst.pre-wslab"
    echo "preserved existing $name hook as $dst.pre-wslab (chained)"
  fi
  install -m 0755 "$src" "$dst"
  echo "installed $name hook -> $dst"
done
