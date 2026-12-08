#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
prefix="${PREFIX:-$HOME/.local}"

cd "$repo_dir"
make build

install -d "$prefix/share/ryostore"
cp -R content/. "$prefix/share/ryostore/"
install -Dm755 build/ryostore-content "$prefix/bin/ryostore-content"
install -Dm755 build/ryostore-app "$prefix/bin/ryostore-app"
install -Dm755 build/ryostore-portable "$prefix/bin/ryostore-portable"
install -Dm644 packaging/dev.ryoku.Ryostore.desktop "$prefix/share/applications/dev.ryoku.Ryostore.desktop"
install -Dm644 packaging/dev.ryoku.Ryostore.metainfo.xml "$prefix/share/metainfo/dev.ryoku.Ryostore.metainfo.xml"
install -Dm644 assets/ryostore-app.svg "$prefix/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg"

printf 'Installed Ryostore to %s\n' "$prefix"
