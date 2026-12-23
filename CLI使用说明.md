# 小熊日程发布工具 1.0.0

选择运行构建任务的操作系统和架构目录。Windows x64 用 windows-amd64/bearlist.exe，Linux 用 linux-amd64 或 linux-arm64，macOS 用 darwin-amd64 或 darwin-arm64。Unix 若缺执行权限，先执行 chmod +x 对应文件。以下假设已将程序加入 PATH。命令里的目标平台表示要发布的安装包，和当前执行 CLI 的系统无关。

## 一次配置

在官网后台启用腾讯云 COS，进入「发布令牌」按平台设置名称、权限和期限。自动发布需勾选「允许直接发布」。令牌仅显示一次，存入 CI 的凭据管理中。把「对象存储」页面的 CLI 发布地址放入 BEAR_RELEASE_URL，令牌放入 BEAR_RELEASE_TOKEN。请勿将腾讯云长期凭据或更新签名私钥传给官网发布接口。

请配套更新 CLI 和官网。构建机只向官网发送安装包，新版 CLI 按平台独立连接，每片 32 KiB（旧版官网兼容模式为 512 KiB），遇到临时网络故障最多重试两次。CLI 会拒绝上传重定向和旧版官网返回的外部上传地址。官网校验安装包并保存到对象存储。自动化任务建议使用仅草稿令牌并传入 --draft，审核后再发布。

## 构建后发布

项目根目录先运行 node installer/clients.mjs 生成构建结果。桌面包需提前配置与公钥匹配的 BEAR_UPDATE_KEY。BUILD_DIR 为本次构建最后输出的目录，不能指向整个 build。按实际情况修改版本说明示例，审核功能与兼容性，确保 version 和 clients.json 中的版本一致。多个目标在同一批提交时须位于同一构建目录。

```sh
bearlist release publish --manifest "$BUILD_DIR/clients.json" --notes examples/2.2.0.yaml --target windows-amd64,android --dry-run
bearlist release publish --manifest "$BUILD_DIR/clients.json" --notes examples/2.2.0.yaml --target windows-amd64,android --draft
```

PowerShell 构建后也可直接使用下面的示例，将环境变量 BUILD_DIR 设为本次构建目录。在工具包根目录运行。

```powershell
./windows-amd64/bearlist.exe release publish --manifest "$env:BUILD_DIR/clients.json" --notes examples/2.2.0.yaml --target windows-amd64,android --draft
if ($LASTEXITCODE -ne 0) { throw "官网发布失败" }
```

- 本地预检只检查声明、文件、大小、摘要及桌面更新签名，不访问官网。服务端还会检查 Android 发行证书、应用标识、版本号与构建号。单文件上限 256 MiB。
- 加 --draft 上传草稿，在官网后台核对明细并点击确认发布。仅草稿令牌不能直接发布。多目标任一失败时整批不公开。命令结束输出任务号及链接。可使用同一令牌执行 bearlist release status 任务号。若所有文件均已显示「官网已接收」，但提交草稿时断线，原命令加 --draft --resume 任务号 即可核对并续交，请在创建任务后一小时内执行。文件尚未传完时请重新运行原命令。发布失败以非零退出码通知 CI。
- 旧版本桌面包可用 --package 替代 --manifest，同目录需有相应平台签名清单。示例命令如下。

```sh
bearlist release publish --package ./BearList-2.2.0-linux-amd64.deb --build 20200 --target linux-amd64 --notes examples/2.2.0.yaml
```

- 目标可为 windows-amd64、linux-amd64、linux-arm64、darwin-amd64、darwin-arm64、android、ios。iOS 用 clients.json 提供版本与构建号，在 YAML 中增加 ios 条目，填写 version、title、changes、features 和 store（https://apps.apple.com/ 下的正式应用链接），不会上传 IPA。源码、PWA、密钥及未指定文件不参与上传。
- 版本说明中 changes 和 features 是两个独立数组，分别记录更新与完整功能快照。变更条目前缀可用新增、优化、修复、移除。后续可在后台修订说明和兼容性。正式发布后，同平台版本号不能换包，需递增版本。补录旧版按版本号排序，日期为官网记录的实际发布时间。撤回需填写原因，记录仍可见但停止分发。
