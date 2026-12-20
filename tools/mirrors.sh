#!/usr/bin/env bash
export GOPROXY='https://goproxy.cn'
export GOSUMDB='sum.golang.org https://goproxy.cn/sumdb/sum.golang.org'
export GOTOOLCHAIN='local'
export GONOPROXY='none'
export NPM_CONFIG_REGISTRY='https://registry.npmmirror.com'
export NPM_CONFIG_AUDIT='false'
export PLAYWRIGHT_DOWNLOAD_HOST='https://cdn.npmmirror.com/binaries/playwright'
export NODEJS_ORG_MIRROR='https://npmmirror.com/mirrors/node'
# Probe the same public tarball without credentials. Reuse the decision across steps.
if [[ -z ${BEAR_BUILD_REGION:-} ]]; then
  BEAR_BUILD_REGION=cn
  if [[ ${GITHUB_ACTIONS:-} == true ]]; then BEAR_BUILD_REGION=global; fi
  if probe_dir=$(mktemp -d); then
    probe_npm() {
      local speed
      speed=$(curl -q -fsSL --proto '=https' --connect-timeout 3 --max-time 8 \
        -o /dev/null -w '%{speed_download}' "$1/lodash/-/lodash-4.17.21.tgz") || speed=0
      printf '%s\n' "$speed"
    }
    probe_npm https://registry.npmmirror.com > "$probe_dir/cn" &
    cn_pid=$!
    probe_npm https://registry.npmjs.org > "$probe_dir/global" &
    global_pid=$!
    wait "$cn_pid" "$global_pid"
    cn_speed=$(cat "$probe_dir/cn")
    global_speed=$(cat "$probe_dir/global")
    if (( cn_speed > global_speed )); then BEAR_BUILD_REGION=cn; fi
    if (( global_speed > cn_speed )); then BEAR_BUILD_REGION=global; fi
    echo "Dependency probe (B/s): cn=$cn_speed global=$global_speed selected=$BEAR_BUILD_REGION" >&2
    rm -f "$probe_dir/cn" "$probe_dir/global"
    rmdir "$probe_dir"
    unset -f probe_npm
  fi
fi
export BEAR_BUILD_REGION
export NPM_CONFIG_REPLACE_REGISTRY_HOST='always'
export GO_DOWNLOAD_ROOT='https://mirrors.aliyun.com/golang'
if [[ $BEAR_BUILD_REGION == global ]]; then
  export GOPROXY='https://proxy.golang.org'
  export GOSUMDB='sum.golang.org'
  export NPM_CONFIG_REGISTRY='https://registry.npmjs.org'
  export NODEJS_ORG_MIRROR='https://nodejs.org/dist'
  export GO_DOWNLOAD_ROOT='https://go.dev/dl'
  unset PLAYWRIGHT_DOWNLOAD_HOST
fi
