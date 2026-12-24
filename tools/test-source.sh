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
git -C "$site/src" config http.curloptResolve github.com:443:192.0.2.2
echo updated > "$remote/version"
second=$(commit second)
sed -e 's|^base=/software/bearlist$|base=$fixture|' -e 's|^repo=https:.*|repo=$remote|' \
    -e 's|^export PATH=.*|export PATH="$fixture/bin:$PATH"|' ops/cvm/website-receive > "$tmp/receiver"
grep -Fxq 'base=$fixture' "$tmp/receiver"
grep -Fxq 'repo=$remote' "$tmp/receiver"
# No outbound traffic. Deliberately rank the published endpoints out of declaration order.
cat > "$tmp/bin/curl" <<'SH'
#!/bin/bash
set -eu
[[ -z ${CLOUD_READ_TOKEN:-} && " $* " != *fixture_credential* && " $* " != *Authorization* ]] || exit 1
[[ $1 == -q && "$*" == *'--max-time 6'* && "${!#}" == https://github.com/bearlist-app/app.git/info/refs* ]]
if [[ -f $fixture/offline ]]; then exit 28; fi
if [[ -f $fixture/recover && ! -s $fixture/routes ]]; then exit 28; fi
case "$*" in
  *20.205.243.166*) echo '200 text/html 0.001 20.205.243.166'; exit ;;
  *20.27.177.113*) value="0.210 20.27.177.113" ;;
  *20.200.245.247*) value="0.020 20.200.245.247" ;;
  *) value="0.540 192.0.2.1" ;;
esac
echo "200 application/x-git-upload-pack-advertisement $value"
SH
cat > "$tmp/bin/timeout" <<'SH'
#!/bin/bash
set -eu
[[ $PWD == "$fixture/website/src" && " $* " == *" pull --ff-only "* && " $* " == *" origin main " ]]
echo pull >> "$fixture/order"
[[ " $* " == *' http.curloptResolve= '* && " $* " == *' http.sslVerify=true '* && " $* " == *' http.followRedirects=false '* ]]
case " $* " in
  *' http.curloptResolve=github.com:443:20.200.245.247 '*) echo fast ;;
  *' http.curloptResolve=github.com:443:20.27.177.113 '*) echo next ;;
  *' http.curloptResolve=github.com:'*) echo unexpected ;;
  *) echo dns ;;
esac >> "$fixture/routes"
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
  : > "$tmp/routes"
  : > "$tmp/order"
  if fail_pull=$2 bash "$tmp/receiver" <<< "$1"; then echo 'Expected failure'; exit 1; fi
}
reject "$second" yes > "$tmp/exhausted"
[[ $(cat "$tmp/routes") == $'fast\nnext\ndns' ]]
[[ $(cat "$tmp/order") == $'pull\npull\npull' && $(git -C "$site/src" rev-parse HEAD) == "$first" ]]
touch "$tmp/recover"
reject "$second" yes
[[ $(cat "$tmp/routes") == $'dns\nfast\nnext' ]]
rm "$tmp/recover"
reject "$second" no > "$tmp/success"
[[ $(cat "$tmp/order") == "pull"$'\n'"build $second" ]]
touch "$tmp/offline"
reject "$first" no
[[ $(cat "$tmp/routes") == dns ]]
[[ $(cat "$tmp/order") == pull ]]
[[ $(git -C "$site/src" config --get http.curloptResolve) == github.com:443:192.0.2.2 ]]
echo 'PASS: automatic route selection, HTTP/1.1 retry, DNS fallback, failed pull blocks build, failed build blocks activation, stale SHA rejected'

# Run the SSH step with the receiver output captured above. No real key or network.
workflow=.github/workflows/deploy-website.yml
# Extract the exact inline steps. Each run block ends at the next YAML key.
extract_step() {
  awk -v marker="$1" '
    index($0,marker) { found=1 }
    found && /^        run: \|$/ { body=1; next }
    body && /^          / { print substr($0,11); next }
    body && NF { exit }
  ' "$workflow" > "$tmp/$2"
  test -s "$tmp/$2"
}
extract_step 'id: release' job
extract_step 'name: Summarize CVM deployment' summary
extract_step 'name: Summarize rehearsal' rehearsal
mkdir "$tmp/mock"
cat > "$tmp/mock/ssh" <<'SH'
#!/bin/bash
set -eu
read -r sha
[[ $sha == "$GITHUB_SHA" ]]
echo '::warning::fixture_credential'
echo 'github-source-v1 pull 1 fixture_credential default 0 1 1'
echo 'fixture_credential' >&2
if [[ $scenario != legacy ]]; then cat "$fixture/$scenario"; fi
echo "website-deployed $sha"
if [[ $scenario == exhausted ]]; then exit 1; fi
SH
chmod +x "$tmp/mock/ssh"
job() {
  local rc=0 result=success
  local run="$tmp/$1-run"
  mkdir "$run"
  RUNNER_TEMP="$run" PATH="$tmp/mock:$PATH" scenario=$1 GITHUB_SHA=$second MODE=deploy \
    KEY=test KNOWN=test PORT=22 HOST=example.invalid LOGIN=test bash "$tmp/job" > "$tmp/$1.log" 2>&1 || rc=$?
  if (( rc )); then result=failure; fi
  RUNNER_TEMP="$run" GITHUB_SHA=$second RESULT=$result MODE=deploy \
    GITHUB_STEP_SUMMARY="$tmp/$1.md" bash "$tmp/summary" || exit 1
  if grep -Fq fixture_credential "$tmp/$1.log" "$tmp/$1.md"; then exit 1; fi
  return "$rc"
}
job success
grep -E 'CVM GitHub pull · 成功 · 入口 20\.200\.245\.247 · 重试 0 次 · 本次 [0-9]+ ms · 累计 [0-9]+ ms' "$tmp/success.log"
grep -q 'healthy on npm_default' "$tmp/success.log"
job legacy
grep -q '未收到 GitHub' "$tmp/legacy.log"
grep -q 'healthy on npm_default' "$tmp/legacy.log"
if job exhausted; then exit 1; fi
grep -F '入口 20.27.177.113 · 协议 HTTP/1.1' "$tmp/exhausted.log"
grep -F '失败 (exit=124) · 入口 dns · 重试 2 次' "$tmp/exhausted.log"
if grep -q 'healthy on npm_default' "$tmp/exhausted.log"; then exit 1; fi
echo 'PASS: filtered Actions output, elapsed time, retries, legacy receiver and SSH failure'

grep -Fq '生产部署成功' "$tmp/success.md"
grep -Eq '生产部署阶段耗时 [0-9]+ ms' "$tmp/success.md"
grep -Eq '^\| 1 \| pull \| 20\.200\.245\.247 \| default \| 成功 \| 0 \| [0-9]+ ms \| [0-9]+ ms \|$' "$tmp/success.md"
grep -Fq '未收到 CVM 选路记录' "$tmp/legacy.md"
grep -Fq '生产部署失败' "$tmp/exhausted.md"
grep -Fq '| 3 | pull | dns | default | 失败 (exit=124) | 2 |' "$tmp/exhausted.md"
[[ $(grep -c '^| [123] |' "$tmp/exhausted.md") == 3 ]]
# A successful fetch must not hide a subsequent activation or health-check failure.
GITHUB_STEP_SUMMARY="$tmp/failed.md" RUNNER_TEMP="$tmp/success-run" MODE=deploy \
  GITHUB_SHA=$second RESULT=failure bash "$tmp/summary"
grep -Fq '生产部署失败' "$tmp/failed.md"
grep -Fq '| 成功 |' "$tmp/failed.md"
for result in success failure; do
  GITHUB_STEP_SUMMARY="$tmp/$result-check.md" GITHUB_SHA=$second RESULT=$result bash "$tmp/rehearsal"
  grep -Fq '未执行生产部署' "$tmp/$result-check.md"
done
echo 'PASS: Actions Summary, retry rows, deployment failure, missing records and rehearsal'
