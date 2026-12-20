# 小熊清单官网

**腾讯云 CVM 一键部署** 见 [GitHub Actions 与服务器初始化](ops/cvm/README.md)。在 Actions 中运行 Deploy Website，CVM 按校验通过的 main 提交执行 Docker Compose 本地构建，官网接入已有的 npm_default 网络。

本仓库包含独立的 Go 模块、前端和桌面更新签名校验协议。官网的 SQLite 数据、管理员、COS 设置、令牌和更新路径与应用云服务独立。使用 [部署说明](deploy/部署说明.md) 与 [CLI 使用说明](CLI使用说明.md)。交付包中的程序已编译，部署时无需源码。

## 源码构建

使用 Node.js 24 和 Go 1.27.5，在本仓库根目录构建。

```sh
source ./tools/mirrors.sh
npm ci
npm run build
mkdir -p build
go build -o build/bearlist ./cmd/bearlist
go build -o build/site ./cmd/site
go vet ./...
go test -count=1 ./...
```

前端构建目录为 cmd/site/dist，由 Go 编译时嵌入。PowerShell 可在仓库根目录运行 ./package.ps1 重建发布目录与离线镜像。脚本需能访问 Docker 引擎和 Alpine 基础镜像，使用 BuildKit。不会动正式服务。切换发行公钥需检查 internal/pub/pub.go 的 Key 与客户端仓库 apps/desktop/update.pub 一致。

## 本地验证

测试依赖本地 HTTP 回环。Go 测试使用临时数据和本机内存对象服务，调用真实腾讯云 COS Go SDK，模拟端检查鉴权头或预签名参数的存在，不对签名进行腾讯云侧鉴权。未提供样例时，仅跳过真实安装包和浏览器扩展测试。执行完整测试前将以下环境变量配置为绝对路径。

- QA_DIR 指向包含 2.2.0 真实签名 MSI、windows-amd64.json、APK 与 clients.json 的同一构建目录。
- QA_CLI 指向此次编译的本机 CLI。QA_NOTES 指向 examples/2.2.0.yaml。QA_LINUX 可指向含同目录签名清单的 2.2.0 Linux amd64 DEB。
- QA_BROWSER 指向 test.cjs，QA_OUT 是独立截图目录。安装 Playwright 并提供可解析的 NODE_PATH，QA_CHANNEL 默认 msedge。
- 在 website 运行 go test -count=1 -v -cover ./...。生产环境请另外验证实际 COS 权限与外部域名，不能以模拟测试代替上线验收。

## 目录

- web 和 static 保存官网与后台、现有小熊图标及内置 ImageGen 绘制的透明小熊图集。图集提示词见 [视觉资产](视觉资产.md)。
- cmd/site 实现访问控制、发布、分平台下载、更新、备份与恢复。
- cmd/bearlist 和 internal/pub 实现 CLI、发布清单和校验。
- deploy 是安装模板，examples 是按平台维护的版本说明。
