#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_dir"

if [[ ! -x build/ryostore-nix ]]; then
  printf 'build/ryostore-nix is missing. Run make build first.\n' >&2
  exit 1
fi

sudo install -Dm755 build/ryostore-nix /usr/local/bin/ryostore-nix
sudo /usr/local/bin/ryostore-nix setup

printf 'Ryostore declarative installs are ready. Refresh status or relaunch Ryostore.\n'
