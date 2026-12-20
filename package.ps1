$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
function Test-BearBuildResult {if($LASTEXITCODE -ne 0){throw "构建命令失败，退出码 $LASTEXITCODE"}}
. ./tools/mirrors.ps1
npm.cmd ci
Test-BearBuildResult
npm.cmd run build
Test-BearBuildResult
go vet ./...
Test-BearBuildResult
go test -count=1 ./...
Test-BearBuildResult
$output=Join-Path $PSScriptRoot ('build/website-'+(Get-Date -Format yyyyMMddHHmmss))
$site=Join-Path $output 'website-docker'
$cli=Join-Path $output 'bearlist-cli'
New-Item -ItemType Directory -Path $site,$cli | Out-Null
Get-ChildItem deploy -Force | Copy-Item -Destination $site
Copy-Item CLI使用说明.md $cli
Copy-Item examples $cli -Recurse
$old=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED)
try{
 $env:CGO_ENABLED='0'
 foreach($p in @('windows-amd64','linux-amd64','linux-arm64','darwin-amd64','darwin-arm64')){
  $env:GOOS,$env:GOARCH=$p.Split('-')
  $name=if($env:GOOS -eq 'windows'){'bearlist.exe'}else{'bearlist'}
  go build -trimpath -ldflags '-s -w' -o "$cli/$p/$name" ./cmd/bearlist
  Test-BearBuildResult
  if($env:GOOS -eq 'linux'){
   go build -trimpath -ldflags '-s -w' -o "$site/bin/site-$env:GOARCH" ./cmd/site
   Test-BearBuildResult
  }
 }
}finally{$env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$old}
foreach($arch in @('amd64','arm64')){
 $tag=if($arch -eq 'amd64'){'1.0.0'}else{'1.0.0-arm64'}
 docker build --platform "linux/$arch" -t "bearlist-website:$tag" $site
 Test-BearBuildResult
 docker image save -o "$site/bearlist-site-$arch.tar" "bearlist-website:$tag"
 Test-BearBuildResult
}
Compress-Archive -LiteralPath $site -DestinationPath "$site.zip"
Compress-Archive -LiteralPath $cli -DestinationPath "$cli.zip"
Write-Output $output
