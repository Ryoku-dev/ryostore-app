#!/usr/bin/env bash
set -euo pipefail

archive=$(realpath "${1:?update archive}")
revision=${2:?source revision}
root=$(cd "$(dirname "$0")/.." && pwd)
bundle=$(mktemp -d)
trap 'rm -rf "$bundle"' EXIT
chmod 755 "$bundle"
tar -xzf "$archive" -C "$bundle"

test_image() {
  local image=$1 packages=$2
  docker run --rm \
    -v "$bundle:/bundle:ro" \
    -v "$root:/repo:ro" \
    -e "RYOSTORE_TEST_REVISION=$revision" \
    "$image" sh -euc '
      sh -ec "$1"
      setpriv --reuid=65534 --regid=65534 --clear-groups \
        sh -euc "
          test \"\$(/bundle/bin/ryostore-app --verify-update)\" = \"\$RYOSTORE_TEST_REVISION\"
          python3 /repo/tools/test-content.py /bundle/bin/ryostore-content /bundle/share/ryostore
          RYOSTORE_TEST_STANDALONE=1 python3 /repo/tools/test-all-entries.py /bundle/bin/ryostore-content /bundle/share/ryostore
        "
    ' sh "$packages"
}

test_image archlinux:base \
  'pacman -Syu --noconfirm --needed python wayland libxkbcommon libxkbcommon-x11 libx11 libxcb libxcursor libxfixes libglvnd vulkan-icd-loader libffi util-linux'
test_image fedora:44 \
  'dnf install -y python3 libwayland-client libwayland-cursor libwayland-egl libxkbcommon libxkbcommon-x11 libX11 libX11-xcb libxcb libXcursor libXfixes libglvnd-egl vulkan-loader libffi util-linux'
test_image ghcr.io/void-linux/void-glibc-full:latest \
  'xbps-install -Suy && xbps-install -Sy python3 wayland libxkbcommon libxkbcommon-x11 libX11 libxcb libXcursor libXfixes libglvnd vulkan-loader libffi util-linux'
