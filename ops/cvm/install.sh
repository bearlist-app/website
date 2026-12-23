#!/bin/bash
# Run once as root from a reviewed copy of ops/cvm, never via the deploy key.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
[[ $EUID == 0 && $(uname -m) == x86_64 ]] || { echo 'Requires root on Linux amd64'; exit 1; }
[[ ${1:-} =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]] || { echo 'Usage: bash install.sh https://your.website.domain'; exit 1; }
command -v curl >/dev/null || echo 'Install curl to enable automatic GitHub endpoint selection' >&2
for tool in git docker openssl visudo flock runuser python3 timeout; do command -v "$tool" >/dev/null || { echo "Missing $tool"; exit 1; }; done
id deploy >/dev/null
docker compose version
docker buildx version
docker network inspect npm_default >/dev/null
base=/software/bearlist
site=$base/website
for path in "$base" "$site" "$base/scripts" "$base/backups" "$base/backups/website" "$base/logs" "$base/logs/website" "$site/data"; do
  [[ ! -L $path ]] || { echo "Refusing symlink $path"; exit 1; }
done
if [[ -d $site && ! -f $site/.cvm-installed && -n $(ls -A "$site") ]]; then
  echo 'Existing website files found. Preserve and inspect before installing.'
  exit 1
fi
install -d -o root -g deploy -m 750 "$base" "$base/scripts" "$base/logs" "$base/backups"
install -d -o root -g root -m 700 "$site" "$base/backups/website" "$base/logs/website"
touch "$site/.cvm-installed"
install -d -o 65532 -g 65532 -m 700 "$site/data"
if [[ ! -e $site/.env ]]; then
  [[ ! -e $site/data/website.db ]] || { echo 'Restore existing .env first'; exit 1; }
  {
    echo "SITE_URL=$1"
    echo "SITE_ADMIN_PASSWORD=$(openssl rand -hex 24)"
    echo "SITE_BACKUP_KEY=$(openssl rand -hex 32)"
  } > "$site/.env"
fi
chmod 600 "$site/.env"
install -m 600 compose.yaml "$site/compose.yaml"
install -m 755 website-ssh website-receive "$base/scripts/"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
echo 'deploy ALL=(root) NOPASSWD: /software/bearlist/scripts/website-receive ""' > "$tmp"
visudo -cf "$tmp"
install -m 440 "$tmp" /etc/sudoers.d/bearlist-website

# Replace just the website test command. Preserve all other keys, including Cloud.
cd /
runuser -u deploy -- python3 - <<'PY'
from pathlib import Path
from os import replace
from tempfile import NamedTemporaryFile
p = Path("/home/deploy/.ssh/authorized_keys")
lines = p.read_text().splitlines(keepends=True)
old = 'restrict,command="/usr/bin/echo website-ssh-ok" '
new = 'restrict,command="/software/bearlist/scripts/website-ssh" '
matches = [i for i, line in enumerate(lines) if line.startswith((old, new))]
if len(matches) != 1:
    raise SystemExit("Expected exactly one restricted website key in authorized_keys")
i = matches[0]
lines[i] = lines[i].replace(old, new, 1)
with NamedTemporaryFile(mode="w", dir=p.parent, delete=False) as f:
    f.writelines(lines)
replace(f.name, p)
PY
echo "Website deploy key enabled. Existing .env preserved on reinstall."
grep '^SITE_URL=' "$site/.env"
