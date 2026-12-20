#!/usr/bin/env bash
set -euo pipefail
source ./tools/mirrors.sh
if [[ -n ${GITHUB_ENV:-} ]]; then echo "BEAR_BUILD_REGION=$BEAR_BUILD_REGION" >> "$GITHUB_ENV"; fi

# Bootstrap the pinned Go toolchain through the checked module proxy.
version=$(awk '/^go / { print $2; exit }' go.mod)
if [[ $RUNNER_OS == macOS && $RUNNER_ARCH == ARM64 ]] && ! command -v go >/dev/null; then
  [[ "$version" == "1.27.5" ]] || { echo "请先更新 macOS Go 校验值"; exit 1; }
  dir=$(mktemp -d)
  curl -fsSL --proto '=https' --retry 3 "$GO_DOWNLOAD_ROOT/go$version.darwin-arm64.tar.gz" -o "$dir/go.tgz"
  echo "fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0  $dir/go.tgz" | shasum -a 256 -c -
  tar -xzf "$dir/go.tgz" -C "$dir"
  goroot="$dir/go"
else
  goroot=$(GOTOOLCHAIN="go$version" go env GOROOT | tr -d '\r')
fi
case "$RUNNER_OS" in
  Windows) echo "$goroot\\bin" >> "$GITHUB_PATH"; os=win; ext=zip ;;
  macOS) echo "$goroot/bin" >> "$GITHUB_PATH"; os=darwin; ext=tar.gz ;;
  Linux) echo "$goroot/bin" >> "$GITHUB_PATH"; os=linux; ext=tar.gz ;;
  *) exit 1 ;;
esac

case "$RUNNER_ARCH" in
  X64) arch=x64 ;;
  ARM64) arch=arm64 ;;
  *) exit 1 ;;
esac
v=v24.9.0
name=node-$v-$os-$arch
archive=$name.$ext
work=$(mktemp -d)
cd "$work"
for file in SHASUMS256.txt "$archive"; do
  curl --fail --silent --show-error --location --proto '=https' --retry 3 "$NODEJS_ORG_MIRROR/$v/$file" -o "$file"
done
awk -v archive="$archive" '$2==archive {print}' SHASUMS256.txt > checksum
if command -v sha256sum >/dev/null; then
  sha256sum -c checksum
else
  shasum -a 256 -c checksum
fi
if [[ $os == win ]]; then
  ARCHIVE="$archive" pwsh.exe -NoProfile -Command 'Expand-Archive -LiteralPath $env:ARCHIVE -DestinationPath .'
  cygpath -w "$work/$name" >> "$GITHUB_PATH"
else
  tar xzf "$archive"
  echo "$work/$name/bin" >> "$GITHUB_PATH"
fi
