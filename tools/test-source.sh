#!/bin/bash
# Exercise the actual receiver without a network or Docker daemon.
set -euo pipefail
cd "$(dirname "$0")/.."
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ALLOW_PROTOCOL=file
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export fixture=$tmp remote=$tmp/upstream
if command -v cygpath >/dev/null; then remote=$(cygpath -m "$remote"); fi
site=$tmp/website
mkdir -p "$site/data" "$tmp/logs/website" "$tmp/bin" "$remote/ops/cvm"
touch "$site/.env"
cp ops/cvm/compose.yaml "$site/"
cp ops/cvm/compose.yaml "$remote/ops/cvm/"
git -C "$remote" init -q -b main
commit() {
  git -C "$remote" add .
  git -C "$remote" -c user.name=test -c user.email=test@example.org commit -qm "$1"
  git -C "$remote" rev-parse HEAD
}
first=$(commit first)
git clone -q "$remote" "$site/src"
echo updated > "$remote/version"
second=$(commit second)
sed -e 's|^base=/software/bearlist$|base=$fixture|' -e 's|^repo=https:.*|repo=$remote|' \
    -e 's|^export PATH=.*|export PATH="$fixture/bin:$PATH"|' ops/cvm/website-receive > "$tmp/receiver"
grep -Fxq 'base=$fixture' "$tmp/receiver"
grep -Fxq 'repo=$remote' "$tmp/receiver"
cat > "$tmp/bin/timeout" <<'SH'
#!/bin/bash
set -eu
[[ $PWD == "$fixture/website/src" && " $* " == *" pull --ff-only "* && " $* " == *" origin main " ]]
echo pull >> "$fixture/order"
if [[ $fail_pull == yes ]]; then exit 124; fi
while [[ $1 != git ]]; do shift; done
exec "$@"
SH
cat > "$tmp/bin/docker" <<'SH'
#!/bin/bash
case "$1" in
  info) echo "$fixture" ;;
  container) exit 1 ;;
  compose)
    if [[ "$*" == *"build website" ]]; then
      echo "build $(git -C src rev-parse HEAD)" >> "$fixture/order"
    else
      echo unexpected >> "$fixture/order"
    fi
    exit 1 ;;
esac
SH
for tool in sleep flock; do printf '#!/bin/bash\nexit 0\n' > "$tmp/bin/$tool"; done
chmod +x "$tmp/bin/"*
reject() {
  : > "$tmp/order"
  if fail_pull=$2 bash "$tmp/receiver" <<< "$1"; then echo 'Expected failure'; exit 1; fi
}
reject "$second" yes
[[ $(cat "$tmp/order") == $'pull\npull\npull' && $(git -C "$site/src" rev-parse HEAD) == "$first" ]]
reject "$second" no
[[ $(cat "$tmp/order") == "pull"$'\n'"build $second" ]]
reject "$first" no
[[ $(cat "$tmp/order") == pull ]]
echo 'PASS: failed pull blocks build, failed build blocks activation, stale SHA rejected'
