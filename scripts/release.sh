#!/usr/bin/env bash
# Builds the program for every platform into out/release: archives, checksums and lists of the parts (SBOM).
# The same commit gives the same archives. Needs Go and a built viewer (npm --prefix viewer run build).
set -euo pipefail
cd "$(dirname "$0")/.."

version=$(sed -n 's/^\tVersion *= "\(.*\)"$/\1/p' version.go)
if [ $# -gt 0 ] && [ "$1" != "v$version" ]; then
  echo "tag $1 does not belong to version $version in version.go" >&2
  exit 1
fi
test -f viewer/dist/lib/nosquare-viewer.js || { echo "the viewer is not built" >&2; exit 1; }
go run ./internal/cmd/licenses -check

out=out/release
rm -rf out/release out/stage
mkdir -p "$out" out/stage
day=$(git log -1 --format=%cI)
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*} arch=${target#*/}
  name=nosquare_${version}_${os}_${arch}
  dir=out/stage/$name
  mkdir -p "$dir"
  suffix=
  if [ "$os" = windows ]; then suffix=.exe; fi
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -tags viewer -ldflags "-s -w" -o "$dir/nosquare$suffix" ./cmd/nosquare
  cp LICENSE NOTICE README.md CHANGELOG.md "$dir/"
  cp internal/licenses/THIRD_PARTY.txt "$dir/THIRD_PARTY_LICENSES.txt"
  find "$dir" -exec touch -d "$day" {} +
  if [ "$os" = windows ]; then
    (cd out/stage && TZ=UTC zip -qrX "../release/$name.zip" "$name")
  else
    tar -C out/stage --sort=name --owner=0 --group=0 --numeric-owner -cf - "$name" | gzip -n9 >"$out/$name.tar.gz"
  fi
done

if command -v syft >/dev/null; then
  syft scan -q "file:out/stage/nosquare_${version}_linux_amd64/nosquare" -o "spdx-json=$out/nosquare_${version}_program.spdx.json"
else
  echo "syft is not installed: no list of the Go modules" >&2
fi
npm --prefix viewer sbom --omit dev --sbom-format spdx >"$out/nosquare_${version}_viewer.spdx.json"
(cd "$out" && sha256sum -- * >SHA256SUMS)
ls -l "$out"
