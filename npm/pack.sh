#!/bin/sh
# Fills npm/native/ with the binaries from GitHub release $1 (e.g. v0.1.0), after checking their
# checksums, and sets the package version. Used by CI and for the first manual publish.
# It edits npm/package.json's version in place: run `git checkout npm/package.json` afterwards.
set -eu
tag=${1:?usage: pack.sh vX.Y.Z}
ver=${tag#v}
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

gh release download "$tag" -R sahil-ranpariya/treenv -D "$tmp" -p checksums.txt -p '*.tar.gz' -p '*.zip'
if command -v sha256sum >/dev/null 2>&1; then sum="sha256sum -c"; else sum="shasum -a 256 -c"; fi
(cd "$tmp" && $sum checksums.txt)

rm -rf "$here/native"
for t in linux_amd64:linux-x64 linux_arm64:linux-arm64 darwin_amd64:darwin-x64 darwin_arm64:darwin-arm64 windows_amd64:win32-x64 windows_arm64:win32-arm64; do
  src=${t%%:*}
  dst=$here/native/${t##*:}
  mkdir -p "$dst"
  case $src in
    windows_*) unzip -q -j "$tmp/treenv_${ver}_$src.zip" treenv.exe -d "$dst" ;;
    *) tar -xzf "$tmp/treenv_${ver}_$src.tar.gz" -C "$dst" treenv; chmod 0755 "$dst/treenv" ;; # `;`: set -e ignores a failure left of &&
  esac
done
cp "$here/../LICENSE" "$here/LICENSE"
(cd "$here" && npm pkg set version="$ver")
