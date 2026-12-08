#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
revision=${1:?source revision}
output=$(realpath -m "${2:?output archive}")
[[ $revision =~ ^[0-9a-f]{40}$ ]]
[[ $(git -C "$root" rev-parse HEAD) == "$revision" ]]
[[ -z $(git -C "$root" status --porcelain --untracked-files=normal) ]]
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/bin" "$stage/share/ryostore"
cd "$root"
version=$(<VERSION)
for program in ryostore-app ryostore-portable ryostore-nix ryostore-content; do
  go build -trimpath -ldflags "-s -w -X main.version=$version -X main.revision=$revision -X main.updateMode=native" -o "$stage/bin/$program" "./cmd/$program"
done
cp -a content/. "$stage/share/ryostore/"
cmp internal/desktopcatalog/registry.json "$stage/share/ryostore/subshells/registry.json"
cmp internal/desktopcatalog/fastfetch.json "$stage/share/ryostore/fastfetch/registry.json"
python3 tools/test-content.py "$stage/bin/ryostore-content" "$stage/share/ryostore"
install -Dm644 LICENSE "$stage/share/licenses/ryostore-app/LICENSE"
install -Dm644 cmd/ryostore-content/LICENSE "$stage/share/licenses/ryostore-app/Content-engine-LICENSE"
install -Dm644 third_party/lithic/LICENSE "$stage/share/licenses/ryostore-app/Lithic-LICENSE"
for license in internal/ui/assets/*-ATTRIBUTION.txt internal/ui/assets/*-OFL.txt third_party/lithic/fonts/*-OFL.txt; do
  install -Dm644 "$license" "$stage/share/licenses/ryostore-app/$(basename "$license")"
done
(
  cd /
  [[ $(env -u RYOSTORE_CONTENT_ROOT -u RYOSTORE_CONTENT_HELPER "$stage/bin/ryostore-app" --verify-update) == "$revision" ]]
)
mkdir -p "$(dirname "$output")"
tar --hard-dereference -C "$stage" -czf "$output" bin share
sha256sum "$output"
