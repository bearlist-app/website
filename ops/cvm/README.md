# 官网在腾讯云 CVM 上构建与发布

用于已安装 Docker Engine、Compose V2 以上和 Buildx 的 Ubuntu x86_64 主机。CVM 需能访问 GitHub、基础镜像仓库、npmmirror 和 goproxy.cn。主机只需要 Git 和 Docker 等运维工具，无需安装 Go、Node 或镜像仓库。首次部署前用 `docker system df` 与 `df -h /` 检查空间，脚本在 Docker 数据盘不足 3 GiB 时停止，该阈值不能保证构建空间足够。

## 一次性安装

1. 先在本仓库用 Website SSH Test 验证五项 Actions Secrets：`CVM_HOST`、`CVM_PORT`、`CVM_USER`（deploy）、`CVM_WEBSITE_SSH_KEY`、`CVM_KNOWN_HOSTS`。只允许可信人员写入 main 和修改工作流。建议保护 main，限制 Actions 权限。不要把服务器私钥、官网密码或 .env 放进仓库。
2. 用 root 确认 `docker network inspect npm_default` 中有 NPM，且 /home/deploy/.ssh/authorized_keys 中仅有一条以 `restrict,command="/usr/bin/echo website-ssh-ok" ` 开头的官网测试公钥。安装器只替换这一条的固定命令，保留 Cloud 公钥。不要将 deploy 加入 docker 组。
3. 获取已审核的官网提交。在 CVM 上用 root 运行以下命令，将域名替换成真实官网域名。首次要求 /software/bearlist/website 为空或不存在。已有站点先单独完成数据迁移，不要清空目录。

```bash
apt-get update && apt-get install -y git sudo openssl python3 ca-certificates
cd /software/bearlist
git clone --single-branch --branch main https://github.com/bearlist-app/website.git website-installer
bash website-installer/ops/cvm/install.sh https://www.example.com
```

安装器在 /software/bearlist 下写入以下内容。

| 路径 | 用途 |
| --- | --- |
| website/.env | root 专用，首次生成 SITE_URL、SITE_ADMIN_PASSWORD 和 SITE_BACKUP_KEY，重装时不覆盖。及时离线备份 |
| website/compose.yaml | 本地构建和生产运行配置 |
| website/src | 首次部署时克隆，后续仅快进更新。不要在这里改文件或放配置 |
| website/data | 挂载至 /data，UID/GID 65532，保留 SQLite、后台设置及版本记录 |
| website/release.env | 当前和上一版 Git 提交号 |
| scripts/website-ssh、scripts/website-receive | root 管理的受限命令。另安装 /etc/sudoers.d/bearlist-website，仅允许无参数调用接收脚本 |
| logs/website/deploy.log | 构建、切换、错误记录，仅服务器管理员读取 |
| backups/website | 本地停写快照，保留最近三份。快照含敏感数据，另配置 COS 异地备份 |

重装时先在 website-installer 目录执行 `git pull --ff-only`，核对脚本后再次安装。修改域名应编辑 website/.env，不要重新生成备份密钥。构建上下文仅为 src，运行配置与数据库均在上下文外。

官网默认使用渡渡鸟镜像站（华为云 SWR）的 Linux amd64 镜像，按清单摘要固定 Node 24.16.0、Go 1.27.5 和离线包证书阶段的 Alpine。演练探针复用 Compose 中的 Node 镜像。镜像不可用时不静默切换源，如需覆盖请在 website/.env 设置 NODE_IMAGE、GO_IMAGE。GitHub 测试机的独立工具链安装和 npm、Go 依赖源保持不变。

## 点击部署

在 Actions → Deploy Website → Run workflow 中选择 main。默认先运行前端构建、Go 测试和临时 Compose 演练，全部通过后才用 SSH 请求发布。勾选 verify_only 只执行演练。普通 push 不会发布。

Git 仓库位于 /software/bearlist/website/src，上级目录是部署目录。服务器在源码目录中更新 main。已有仓库执行 `git pull --ff-only --no-rebase --no-tags --no-recurse-submodules --quiet origin main`。拉取后核对 HEAD 和 FETCH_HEAD，确认两者都与工作流的提交一致。若 main 已前进，源码可能已更新。更新失败、提交号不符或工作区有变动时，脚本在构建前退出，旧站照常运行。部署日志按顺序记录 git pull、verified source 和 building。确认工作区与目标提交一致后，再执行 `docker compose build website`。如果两者不一致，重新在最新 main 运行。构建使用 Docker 默认网络和 BuildKit 缓存，Node 堆与 Go 运行时设有内存预算，非整个容器的硬性资源限制。构建中旧站保持运行。构建成功后短暂停站，备份数据，再执行 `up -d --no-build --wait`。相同提交重复发布会复用当前镜像。不会推送镜像到外部仓库。

运行时仅加入外部网络 npm_default。Nginx Proxy Manager 的 Proxy Host 选择 http，目标 `bearlist-website`，端口 `8080`，为官网域名启用 HTTPS。无需宿主机映射端口。不要给部署使用的 SSH 密钥开放交互式 shell；Runner 出口地址可能变化。代理需允许安装包上传并保留 Host、Origin、路径。建议限制 /admin 和 /api/admin 访问来源。首次登录 /admin 后配置 COS，参见[官网部署说明](../../deploy/部署说明.md)。官网与 Cloud 分开管理。

## 检查与回滚

```bash
cd /software/bearlist/website
docker compose --env-file .env --env-file release.env ps
docker exec bearlist-website /site health
tail -n 60 /software/bearlist/logs/website/deploy.log
curl -fsS https://www.example.com/healthz
```

如出现 `cmp` 配置不同的提示，先核对并重装服务器端脚本和模板。GitHub 只校验本机容器健康，域名、证书、代理与 COS 仍需分别验证。

新容器启动或健康检查失败时自动尝试恢复旧镜像。首次部署没有上一版。有两次不同版本成功部署后，root 可用 `/software/bearlist/scripts/website-receive --rollback` 切回上一个镜像。回滚不会自动还原数据库或分支。涉及不兼容数据迁移时，应先停止写入并单独验证备份恢复。保留当前及上一版镜像，构建缓存由 Docker 管理，不会执行全局清理。

## GitHub 入口选择和重试

每次部署前，接收脚本用 curl 并行访问系统 DNS 和三个 GitHub 备用地址，验证公开客户端仓库的 Git HTTPS 响应。探测不使用账号令牌，最多等待 6 秒。按响应时间排序并去重，只对本次 Git 命令设置解析地址。域名始终是 github.com，验证 TLS 证书，禁止跟随重定向。无需修改 hosts 或设置固定 IP。

首次克隆和快进拉取最多尝试三次。失败后依次等待 3 秒、6 秒，再换用下一入口。第二次使用 HTTP/1.1，其他尝试使用默认协议。已测入口用完时重新探测。没有可用探测结果、缺少 curl 或 Git 不支持 http.curloptResolve 时使用系统 DNS。建议使用 Ubuntu 自带的 Git 2.43 或更高版本并安装 curl。单次 Git 操作限时 120 秒，持续 45 秒低于 512 字节/秒时会中止。日志中的 route 表示该次选择的入口。所有尝试失败或提交号不符时不进入构建，当前容器继续运行。

实际执行的接收脚本是 `/software/bearlist/scripts/website-receive`。更新 src 不会替换这份副本。更新接收脚本后，请先核对安装文件摘要，并确认部署日志含有 `git pull 1/3`。

### 在 GitHub Actions 查看拉取过程

生产部署的 SSH 步骤按次显示 CVM GitHub 日志。每次开始时可看到 clone 或 pull、入口和协议。dns 表示由系统 DNS 解析，default 表示使用 Git 默认协议设置。每次结束时显示结果、重试次数和毫秒耗时。首次尝试的重试次数为 0，三次均失败时为 2。累计耗时从探测开始计算，包含重新探测和等待，不含后续的源码校验、镜像构建与容器启动。

工作流只展示白名单字段。Git 诊断仍保留在 CVM。旧接收脚本、连接失败或在拉取前退出时，工作流提示未收到选路记录，继续按原有退出码和回执判断部署结果。更换受管接收脚本后，下次部署即可看到记录，无需重启服务。

### 在 Actions Summary 查看部署结果

打开本仓库的部署运行记录，选择 Summary。标题显示生产部署结果，下面列出目标提交和生产步骤耗时。表格按尝试顺序列出 GitHub 入口、协议、拉取结果、重试次数及耗时。最后一行的重试次数为本次拉取的总重试次数。累计拉取耗时已包含探测和重试等待，请勿将各行累计值相加。

部署阶段计时包含 SSH 连接、远端操作和回执检查，不含前置演练。即使拉取成功，后续构建或健康检查仍可能导致部署失败。缺失的记录会标明未知。演练或连接测试不会显示为生产部署成功。此功能复用已安装的选路日志脚本，无需再次更新 CVM。
