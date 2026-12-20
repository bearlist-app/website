$env:NPM_CONFIG_REPLACE_REGISTRY_HOST = 'always'
if ($env:BEAR_BUILD_REGION -eq 'global' -or (!$env:BEAR_BUILD_REGION -and $env:GITHUB_ACTIONS -eq 'true')) {
    $env:GOPROXY = 'https://proxy.golang.org'
    $env:GOSUMDB = 'sum.golang.org'
    $env:GOTOOLCHAIN = 'local'
    $env:GONOPROXY = 'none'
    $env:NPM_CONFIG_REGISTRY = 'https://registry.npmjs.org'
    $env:NPM_CONFIG_AUDIT = 'false'
    $env:PLAYWRIGHT_DOWNLOAD_HOST = $null
    $env:NODEJS_ORG_MIRROR = 'https://nodejs.org/dist'
    return
}
$env:GOPROXY = 'https://goproxy.cn'
$env:GOSUMDB = 'sum.golang.org https://goproxy.cn/sumdb/sum.golang.org'
$env:GOTOOLCHAIN = 'local'
$env:GONOPROXY = 'none'
$env:NPM_CONFIG_REGISTRY = 'https://registry.npmmirror.com'
$env:NPM_CONFIG_AUDIT = 'false'
$env:PLAYWRIGHT_DOWNLOAD_HOST = 'https://cdn.npmmirror.com/binaries/playwright'
$env:NODEJS_ORG_MIRROR = 'https://npmmirror.com/mirrors/node'
