#!/bin/bash
# Run only on an ephemeral GitHub runner. Never run against a deployed website.
set -euo pipefail
[[ ${RUNNER_ENVIRONMENT:-} == github-hosted && ${GITHUB_REPOSITORY:-} == bearlist-app/website ]]
base=/software/bearlist
[[ ! -e $base ]]
sudo useradd -m -s /bin/bash deploy
sudo install -d -o deploy -g deploy -m 700 /home/deploy/.ssh
printf '%s\n' 'restrict,command="/usr/bin/echo website-ssh-ok" ssh-ed25519 placeholder' \
  'restrict,command="/usr/bin/echo cloud-ssh-ok" ssh-ed25519 placeholder' |
  sudo -u deploy tee /home/deploy/.ssh/authorized_keys >/dev/null
docker network create npm_default
sudo bash ops/cvm/install.sh https://website.example.org
sudo bash ops/cvm/install.sh https://website.example.org
sudo grep -q 'cloud-ssh-ok' /home/deploy/.ssh/authorized_keys
[[ $(sudo -u deploy env SSH_ORIGINAL_COMMAND=true "$base/scripts/website-ssh") == website-ssh-ok ]]
request() {
  sudo -u deploy env SSH_ORIGINAL_COMMAND=website-deploy-v1 "$base/scripts/website-ssh" <<< "$1"
}
if request invalid; then exit 1; fi
request "$GITHUB_SHA"
[[ $(sudo git -C "$base/website/src" rev-parse --is-shallow-repository) == true ]]
[[ $(sudo git -C "$base/website/src" rev-list --count HEAD) == 1 ]]
# A valid but unexpected revision must never reach the image build.
unexpected=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
if request "$unexpected"; then exit 1; fi
sudo grep -Fq 'Website: git pull 1/3' "$base/logs/website/deploy.log"
sudo grep -Fq 'main changed; build not started' "$base/logs/website/deploy.log"
if sudo grep -Fq "building $unexpected" "$base/logs/website/deploy.log"; then exit 1; fi
[[ $(sudo git -C "$base/website/src" rev-parse HEAD) == "$GITHUB_SHA" ]]
test -z "$(docker port bearlist-website)"
node_image=$(sudo docker compose -f "$base/website/compose.yaml" config --format json | jq -er '.services.website.build.args.NODE_IMAGE')
[[ $node_image == swr.cn-north-4.myhuaweicloud.com/ddn-k8s/*@sha256:* ]]
docker run --rm --network npm_default "$node_image" node -e \
  'fetch("http://bearlist-website:8080/healthz").then(r=>r.text()).then(t=>{if(t!=="ok")process.exit(1)})'
sudo test -s "$base/website/data/website.db"
request "$GITHUB_SHA"
sudo find "$base/backups/website" -name '*.tar.gz' | grep -q website-
# Model a previous release with a broken entrypoint. Failed activation
# must restore the current image and keep the bind-mounted database.
bad=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
printf 'FROM scratch\nCOPY go.mod /empty\n' | docker build -t "bearlist-website:$bad" -f - .
sudo sed -i "s/^PREVIOUS_TAG=.*/PREVIOUS_TAG=$bad/" "$base/website/release.env"
if sudo "$base/scripts/website-receive" --rollback; then exit 1; fi
docker exec bearlist-website /site health
[[ $(docker inspect -f '{{.Config.Image}}' bearlist-website) == "bearlist-website:$GITHUB_SHA" ]]
sudo grep -Fxq "WEBSITE_TAG=$GITHUB_SHA" "$base/website/release.env"
