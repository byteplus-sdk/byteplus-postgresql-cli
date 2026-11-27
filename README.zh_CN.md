# BytePlus PostgreSQL CLI

BytePlus PostgreSQL CLI 用于管理 BytePlus AIDAP PostgreSQL 的 workspace、
branch、compute、database、role、endpoint 和数据库数据面操作。

源码和问题反馈地址：https://github.com/byteplus-sdk/byteplus-postgresql-cli

## 安装

从 [npmjs.com](https://www.npmjs.com/package/@byteplus-postgresql/cli)
公开 npm registry 安装：

```bash
npx @byteplus-postgresql/cli@latest install
byteplus-postgresql-cli --help
```

本地开发：

```bash
make build
make test
make test-npm
make vet
```

## 认证

推荐先执行：

```bash
byteplus-postgresql-cli --output json status
```

交互式登录：

```bash
byteplus-postgresql-cli login
```

不传 `--region` 时，登录命令会打开可交互的 region 选择器。使用键盘
`↑` / `↓` 选择 region，按 `Enter` 确认；当前可选 region 为
`ap-southeast-1`。选择结果会保存到 profile，并用于后续 API 请求。

脚本或非交互环境请显式传入 region：

```bash
byteplus-postgresql-cli login --region ap-southeast-1
```

无浏览器或跨设备登录可使用 remote 模式：

```bash
byteplus-postgresql-cli login --remote --region ap-southeast-1
```

如果不希望保存 profile region：

```bash
byteplus-postgresql-cli login --skip-region
```

安装命令还会自动注册内置的 `byteplus-postgresql` Skill，供兼容的 agent
客户端发现和使用。设置了 `TRAE_HOME` 时安装到
`$TRAE_HOME/skills/byteplus-postgresql`；否则安装到
`~/.agents/skills/byteplus-postgresql`。

自动化环境使用环境变量：

```bash
export BYTEPLUS_ACCESS_KEY='<access-key-id>'
export BYTEPLUS_SECRET_KEY='<secret-access-key>'
export BYTEPLUS_SESSION_TOKEN='<session-token>' # 可选
export BYTEPLUS_REGION='ap-southeast-1'          # 可选
```

静态 profile 使用：

```bash
byteplus-postgresql-cli configure set \
  --profile default \
  --access-key '<access-key-id>' \
  --secret-key '<secret-access-key>'
```

配置文件为 `~/.byteplus/config.json`。不要提交或打印 AK、SK、STS
token、数据库密码和完整连接 URL。

## 常用操作

```bash
byteplus-postgresql-cli --region ap-southeast-1 workspaces list --output json
byteplus-postgresql-cli workspaces get <workspace-id> --output json
byteplus-postgresql-cli branches list --workspace-id <workspace-id> --output json
byteplus-postgresql-cli computes list \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --output json
byteplus-postgresql-cli databases list \
  --workspace-id <workspace-id> \
  --branch-id <branch-id> \
  --output json
```

写操作遵循先读后写；删除、停止、重启、网络修改、密码重置和非只读 SQL
执行前应确认目标和影响范围。

## 数据库与 MCP

`connection-string`、`psql`、`db query`、`db dump` 和 `db pull` 需要数据面
凭证或本机 PostgreSQL 客户端。MCP 默认使用 stdio：

```bash
byteplus-postgresql-cli mcp serve \
  --workspace-id <workspace-id> \
  --read-only
```

当前内置 MCP 工具均标记为只读，因此 `--read-only` 当前与默认模式暴露相同
的工具集合；它用于防止未来新增写操作工具时被暴露。该参数不替代
BytePlus IAM 权限或数据库角色权限。`query_read_only` 还额外使用 SQL
白名单和服务端强制只读事务。

完整命令和 provider 差异见 `skills/byteplus-postgresql/references/`。
