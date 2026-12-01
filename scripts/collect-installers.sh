#!/bin/bash
# Collect only the native installers produced by this runner's MyGo build.
set -euo pipefail

target_os=${1:?Usage: collect-installers.sh <os> <version>}
version=${2:?Usage: collect-installers.sh <os> <version>}

case "$target_os" in
  darwin)
    targets=("darwin-arm64" "darwin-amd64")
    files=("darwin-arm64/rove-$version-arm64.dmg" "darwin-amd64/rove-$version-amd64.dmg")
    ;;
  windows)
    targets=("windows-amd64")
    files=("windows-amd64/rove-setup-$version-amd64.exe")
    ;;
  linux)
    targets=("linux-arm64" "linux-amd64")
    # Match MyGo's Debian version: prereleases use ~ and replace later - with .
    deb_version=$version
    if [[ "$version" == *-* ]]; then
      prerelease=${version#*-}
      deb_version="${version%%-*}~${prerelease//-/.}"
    fi
    files=("linux-arm64/rove_${deb_version}_arm64.deb" "linux-amd64/rove_${deb_version}_amd64.deb")
    ;;
  *)
    echo "Unsupported installer platform: $target_os" >&2
    exit 1
    ;;
esac

mkdir -p artifacts
for file in "${files[@]}"; do
  if [[ ! -s "build/$file" ]]; then
    echo "Missing or empty installer: build/$file" >&2
    exit 1
  fi
  cp "build/$file" artifacts/
done

# Signed updates: MyGo writes a manifest, an archive and sometimes deltas for
# each target. They go into the release the manifest's URLs name.
for target in "${targets[@]}"; do
  for file in \
    "build/$target"/update-*.json \
    "build/$target"/rove-"$version"-*.tar.gz \
    "build/$target"/rove-*-to-"$version"-*.delta; do
    [[ -e "$file" ]] || continue
    cp "$file" artifacts/
  done
done

# A release that advertises updates must carry a manifest for every target,
# or installed apps cannot find it. Local builds can opt out with
# REQUIRE_UPDATES=0.
if [[ "${REQUIRE_UPDATES:-0}" == 1 ]]; then
  for target in "${targets[@]}"; do
    if ! compgen -G "artifacts/update-$target.json" >/dev/null; then
      echo "Missing update manifest for $target: set MYGO_UPDATER_PRIVATE_KEY for go tool mygo build" >&2
      exit 1
    fi
  done
fi
