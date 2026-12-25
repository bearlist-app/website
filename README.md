# 小熊日程官网

**腾讯云 CVM 一键部署** 见 [GitHub Actions 与服务器初始化](ops/cvm/README.md)。在 Actions 中运行 Deploy Website，CVM 按校验通过的 main 提交执行 Docker Compose 本地构建，官网接入已有的 npm_default 网络。

本仓库包含独立的 Go 模块、前端和桌面更新签名校验协议。官网的 SQLite 数据、管理员、COS 设置、令牌和更新路径与应用云服务独立。使用 [部署说明](deploy/部署说明.md) 与 [CLI 使用说明](CLI使用说明.md)。交付包中的程序已编译，部署时无需源码。

## Windows 安装方式

官网提供 MSI 和 MSIX 两种文件。Windows 旧客户端继续通过 `/updates/windows-amd64.json` 获取 MSI。MSIX 仅通过下载中心和历史版本页提供，不替换应用内更新。下载中心按 MSI 版本匹配 MSIX，缺包时显示「暂未提供」。商店入口独立显示「即将上架」，商品页可访问后再填写 `web/WindowsDownload.tsx` 的 `storeProductId`。手机只展示手机版本。

### 未签名 MSIX

未签名包与 MSI 使用相同的官网下载入口，点击直接下载。仅支持独立的 Windows 11 测试标识 `BearList.DirectPreview`，不能双击安装，也不接收 MSI 自动更新。普通用户建议选择 MSI。详见 [Microsoft 未签名包使用限制](https://learn.microsoft.com/windows/msix/package/unsigned-package)。

发布机使用 `go run ./cmd/msix-manifest -unsigned -version $version -dir $packageDir -key $privateSeedPath`。该模式省去 Windows 代码签名，仍验证包结构、标识、版本和架构，并为文件摘要及未签名标记生成官网发布清单。与 MSI 同样提交草稿审核，未签名测试包和正式包不可覆盖同版本同目标。商店样包不能用于此流程。

### 发布 Windows 双安装包

1. 在可信 Windows 构建机上准备正式签名的 `BearList-X.Y.Z-windows-amd64.msix`。包内版本为 `X.Y.Z.0`，架构为 x64。核对发行者及应用标识，不使用商店测试样包。
2. 在已装 Windows SDK 且 SignTool 位于 PATH 的环境中执行以下命令。使用现有的 32 字节更新签名种子文件，密钥保留在私有签名环境，不能上传官网或提交到仓库。

   ```powershell
   go run ./cmd/msix-manifest -version $version -dir $packageDir -key $privateSeedPath
   ```

   命令先用 [SignTool](https://learn.microsoft.com/windows/win32/seccrypto/signtool) 校验 Windows 签名，再生成 `windows-amd64-msix.json`。官网验证该发布清单的签名、文件哈希和包结构，Windows 证书信任检查在发布机完成。
3. 后台选择 MSI、MSIX 以及各自的 `windows-amd64.json` 和 `windows-amd64-msix.json`，可与其他同版文件一起提交草稿。也可以用发布 CLI 指定 `--target windows-amd64,windows-amd64-msix --draft`，确保 clients.json 包含两份文件最终哈希，发布说明分别提供两个目标。已有 MSI 时可单独补交同版本 MSIX。审核后统一发布。

## Android 扫码下载

在电脑版「下载中心 → 手机端 → Android」点击「扫码下载」，用安卓手机扫码进入该版本的下载页。微信内请点右上角「···」，选择在浏览器打开，也可以复制页面链接到手机浏览器。

二维码在浏览器本地生成，只包含官网页面地址和已发布安装包的 ID。新版发布后，旧二维码仍指向原版本。撤回该版本后，扫码页会提示安装包已失效。实际下载沿用官网配置的加速域名或 COS 临时签名地址。

## 后台上传新版本

在「对象存储」启用存储后，进入「版本管理 → 上传新版本」。管理员使用登录会话上传，无需创建发布令牌。浏览器通过 HTTPS 访问官网，安装包只发给官网。

1. 选择原始 MSI、PKG、DEB 或已签名的 APK，可同时选择同一版本的多个平台。桌面包必须同时选择对应签名清单，如 Windows x64 的 windows-amd64.json、Apple 芯片的 darwin-arm64.json。不要选择私钥。单个安装包最大 256 MiB。
2. 版本号从包名读取，例如 2.2.1。可选择 clients.json 自动填入构建号，或按构建记录输入。请核对版本号、构建号和平台，填写标题、逐条更新内容和完整功能清单。同批可展开指定平台的单独说明，分别填写更新内容、功能清单和兼容性。
3. 点击「上传并保存草稿」。官网核对签名、内容和大小后保存。刷新页面后可在「待审核草稿」切换平台标签，核对该批文件，同一批次共用一个版本号，分别核对各平台说明后，点击「确认发布全部平台」并再次确认。任一平台校验失败时整批保留为草稿。同平台已发布版本不能换包。
4. 如需退回整批草稿，点击「拒绝草稿」，填写 1 到 500 字的原因并确认。已拒绝的批次保留文件及审核记录，无法发布。修改安装包或说明后可重新提交，已有发布版本不受影响。后台「发布任务」可查看拒绝原因及时间。
5. 「版本记录」按版本号分组。切换平台标签后，查看、编辑说明和撤回只针对当前平台。

## 官网下载加速

后台「对象存储 → 自定义加速域名」可填写 `dl.example.com` 或 `https://dl.example.com`，不支持端口、路径和查询参数。保存后，同一存储桶、地域和目录中已发布的安装包（含历史版本）通过此 HTTPS 域名下载，无需重新上传。其他存储位置仍用 COS 临时签名。清空域名后重新测试并保存即可恢复原下载方式。

1. 在 CDN 配置域名解析、HTTPS 证书和私有 COS 回源。保留对象完整路径，例如 `/releases/android/文件标识/文件名.apk`。仅开放安装包下载路径，禁止列目录和访问备份。APK 应按附件下载并返回 `application/vnd.android.package-archive`。
2. 点击「测试连接」检查 COS 读写及域名格式。若有符合条件的已发布版本，点击「试下载已发布的安装包」，核实下载、文件名和摘要后再「保存并启用」。试下载由浏览器发起，服务器不会访问填写的域名。
3. CDN 直链不附带 COS 凭证、签名或 CDN 访问令牌。适用于允许公开下载的 CDN。官网撤回版本会停止跳转，已有直链可能仍可使用，需要在 CDN 禁用对应路径并清理缓存。CDN 不可用时可清空域名回退。

从 2.2.9 起，桌面端从官网获取签名清单，优先使用响应头 `X-BearList-Update-URL` 中的 HTTPS 加速地址。下载或文件校验失败会回退到官网直连。旧客户端忽略该头，首次升级仍通过原路径完成。请保持 `/updates/` 直接响应并透传该头，禁止重定向和缓存清单。上传、校验、备份继续使用原有通道。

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
- QA_CDN_BROWSER 指向 test-cdn.cjs 的绝对路径，配合 QA_OUT 和 Playwright 验证桌面及手机后台的加速域名设置。
- QA_WINDOWS_BROWSER 指向 test-windows-download.cjs 的绝对路径，配合 Playwright 验证 MSI 和 MSIX 下载、分包校验值、缺包、版本不匹配、商店待上架及移动端布局。QA_OUT 指定截图目录，QA_WEBKIT 可切换为 WebKit。正式上架时同步调整商店链接断言。
- QA_APK_BROWSER 指向 test-apk.cjs 的绝对路径，配合 QA_OUT 和 Playwright 验证扫码下载。测试会解码浏览器实际绘制的二维码，用本机模拟对象存储验证 APK 下载，并检查微信引导、复制链接及安装包失效页面。可设置 QA_WEBKIT 指向 WebKit 可执行文件。
- 在 website 运行 go test -count=1 -v -cover ./...。生产环境请另外验证实际 COS 权限与外部域名，不能以模拟测试代替上线验收。

## 目录

- web 和 static 保存官网与后台、现有小熊图标及内置 ImageGen 绘制的透明小熊图集。图集提示词见 [视觉资产](视觉资产.md)。
- cmd/site 实现访问控制、发布、分平台下载、更新、备份与恢复。
- cmd/bearlist 和 internal/pub 实现 CLI、发布清单和校验。
- deploy 是安装模板，examples 是按平台维护的版本说明。

## 官网数据统计

在管理后台的「数据统计」查看最近 90 天的数据。日期按北京时间划分，默认近 30 天。仅管理员可以按时段查询和导出汇总，开始采集之前的流量无法追溯。

统计页可见时，每次查询结束 5 秒后自动刷新，切回页面时立即查询。上次更新时间按北京时间显示。刷新失败时保留同一时段的上次结果并重试。快捷日期范围跨日自动前移，自选起止日期保持固定。

- 官网在服务端对首页、下载中心、版本历史及 Android 引导页的 HTML 请求计数。刷新计入浏览量，常见爬虫、预取、后台、静态资源、HEAD、DNT 和 GPC 请求跳过。按来源类别、设备、系统和浏览器汇总，识别结果仅供参考。扫码入口包含直接打开引导链接的请求。
- 仅当官网将有效下载请求跳转至加速域名或签名存储地址时计次。按发布记录识别版本和平台，Windows 区分 MSI、MSIX。微信引导、失败、Range 续传、自动更新、商店和绕过官网直连的不计入。次数可能包含重复请求，不表示安装或完整下载。
- 默认无统计标识。访客可在页脚「网站统计与隐私」主动同意或撤回。偏好 Cookie 最多保留 30 天。仅同意后设置最长 30 天的第一方随机访客 Cookie，服务端按日、页面类别保存其带密钥的摘要、次数和首末访问时间。撤回清除访客 Cookie，历史数据按期清理。没有 IP、原始请求头、完整来源网址、设备指纹、地理定位或第三方分析服务。反向代理自身的访问日志需单独管理。
- UV、近五分钟活跃、新老访客、人均浏览页数和转化率仅对应同意统计的浏览器。按选定时段整体去重，不累加各日 UV。转化要求在同一时段内先访问下载中心或扫码页再请求安装包。浏览器切换、清除标识及 Cookie 到期会影响去重。
- 数据目录中的 analytics.db 独立于版本与凭据数据库，使用有界队列和按秒批量写入。每天自动清理超期数据。停止服务可能丢失末批，超载时优先保证下载，后台提示本进程丢弃量。版本库备份与恢复不包含统计库。无需修改部署脚本或设置额外密钥。
