#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ -e .env ]; then echo "已有 .env，保留原配置"; exit 0; fi
umask 077
secret() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
set -C
sed -e "s/^SITE_ADMIN_PASSWORD=.*/SITE_ADMIN_PASSWORD=$(secret)/" -e "s/^SITE_BACKUP_KEY=.*/SITE_BACKUP_KEY=$(secret)/" .env.example > .env
echo "已生成 .env。请安全保存密码与备份密钥，上线前设置域名及 COS 权限。"
