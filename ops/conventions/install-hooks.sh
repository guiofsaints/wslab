#!/usr/bin/env bash
# Install the RDV2 commit-msg and pre-push feedback hooks into THIS clone only.
# Never changes global Git configuration or core.hooksPath; an existing
# non-RDV2 hook is preserved as <name>.pre-rdv2 and chained.
set -euo pipefail
root="$(git rev-parse --show-toplevel)"
hooks="$(cd "$root" && git rev-parse --git-path hooks)"
[[ "$hooks" = /* ]] || hooks="$root/$hooks"
mkdir -p "$hooks"
for name in commit-msg pre-push; do
  src="$root/ops/conventions/hooks/$name" dst="$hooks/$name"
  if [[ -e "$dst" ]] && ! grep -q 'RDV2 .* hook (installed by `make hooks`)' "$dst"; then
    [[ -e "$dst.pre-rdv2" ]] && { echo "error: $dst and $dst.pre-rdv2 both exist; resolve manually" >&2; exit 1; }
    mv "$dst" "$dst.pre-rdv2"
    echo "preserved existing $name hook as $dst.pre-rdv2 (chained)"
  fi
  install -m 0755 "$src" "$dst"
  echo "installed $name hook -> $dst"
done
