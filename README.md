# 小熊清单官网

**腾讯云 CVM 一键部署** 见 [GitHub Actions 与服务器初始化](ops/cvm/README.md)。在 Actions 中运行 Deploy Website，CVM 按校验通过的 main 提交执行 Docker Compose 本地构建，官网接入已有的 npm_default 网络。

本仓库包含独立的 Go 模块、前端和桌面更新签名校验协议。官网的 SQLite 数据、管理员、COS 设置、令牌和更新路径与应用云服务独立。使用 [部署说明](deploy/部署说明.md) 与 [CLI 使用说明](CLI使用说明.md)。交付包中的程序已编译，部署时无需源码。

## 后台上传新版本

在「对象存储」启用存储后，进入「版本管理 → 上传新版本」。管理员使用登录会话上传，无需创建发布令牌。浏览器通过 HTTPS 访问官网，安装包只发给官网。

1. 选择原始 MSI、PKG、DEB 或已签名的 APK，可同时选择同一版本的多个平台。桌面包必须同时选择对应签名清单，如 Windows x64 的 windows-amd64.json、Apple 芯片的 darwin-arm64.json。不要选择私钥。单个安装包最大 256 MiB。
2. 版本号从包名读取，例如 2.2.1。可选择 clients.json 自动填入构建号，或按构建记录输入。请核对版本号、构建号和平台，填写标题、逐条更新内容和完整功能清单。同批可展开指定平台的单独说明，分别填写更新内容、功能清单和兼容性。
3. 点击「上传并保存草稿」。官网核对签名、内容和大小后保存。刷新页面后可在「待审核草稿」切换平台标签，核对该批文件，同一批次共用一个版本号，分别核对各平台说明后，点击「确认发布全部平台」并再次确认。任一平台校验失败时整批保留为草稿。同平台已发布版本不能换包。
4. 如需退回整批草稿，点击「拒绝草稿」，填写 1 到 500 字的原因并确认。已拒绝的批次保留文件及审核记录，无法发布。修改安装包或说明后可重新提交，已有发布版本不受影响。后台「发布任务」可查看拒绝原因及时间。
5. 「版本记录」按版本号分组。切换平台标签后，查看、编辑说明和撤回只针对当前平台。

## 源码构建

GitHub Actions 在下载工具链前并行测速，使用同一份 npm 包对比国内与海外源。后续步骤沿用较快一侧的 Go、Node.js 和 npm 配置。无法测速时 GitHub 使用海外官方源，其他环境默认国内源。Docker 构建仍使用固定的国内加速镜像及国内依赖源，不参与测速。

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

- QA_PC_DIR 指向包含签名清单、clients.json、notes.yaml 和三端安装包的目录，配合 QA_CLI 验证重复提交。设置 QA_ADMIN_BROWSER 为 test-admin-upload.cjs 的绝对路径后，使用 Playwright 和 Edge 测试后台直传及草稿审核页面。设置 QA_REVIEW_BROWSER 为 test-version-review.cjs 的绝对路径可独立验证平台切换、批量拒绝和历史记录隔离。
- QA_DIR 指向包含 2.2.0 MSI 及其独立更新清单签名、windows-amd64.json、APK 与 clients.json 的同一构建目录。
- QA_CLI 指向此次编译的本机 CLI。QA_NOTES 指向 examples/2.2.0.yaml。QA_LINUX 可指向含同目录签名清单的 2.2.0 Linux amd64 DEB。
- QA_BROWSER 指向 test.cjs，QA_OUT 是独立截图目录。安装 Playwright 并提供可解析的 NODE_PATH，QA_CHANNEL 默认 msedge。
- 在 website 运行 go test -count=1 -v -cover ./...。生产环境请另外验证实际 COS 权限与外部域名，不能以模拟测试代替上线验收。

## 目录

- web 和 static 保存官网与后台、现有小熊图标及内置 ImageGen 绘制的透明小熊图集。图集提示词见 [视觉资产](视觉资产.md)。
- cmd/site 实现访问控制、发布、分平台下载、更新、备份与恢复。
- cmd/bearlist 和 internal/pub 实现 CLI、发布清单和校验。
- deploy 是安装模板，examples 是按平台维护的版本说明。
