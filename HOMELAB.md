# Dagu 自维护版

本分支基于 [v2.27.0](https://github.com/dagucloud/dagu/commit/a19e30d4f9a109eef115273f5a96a5cbb1da0420)，修改范围限于自托管实例的原生 OIDC 登录。保留 Community 授权状态、现有 API Key 和本地应急登录。遵循 [GPL-3.0-or-later](LICENSING.md)，分享二进制时一并提供同一提交的对应源码及许可文本。

## 接入目标与评审

设置服务进程环境变量 `DAGU_HOMELAB_LOCAL_PEER` 为本机维护连接的准确源 IP，使用默认路由、HTTPS public_url、builtin 和原生 OIDC。公网同源页面自动进入 OIDC 并在同一标签页返回原路径。退出、错误或一分钟内重复发起时停留在手动重试页面。禁用浏览器会话存储时也需手动登录。此版本不提供跨应用统一退出或即时撤销。

连接来源以 TCP 对端为准。仅指定 IP 保留上游内置登录和机器 API。其他来源的 API 需要本实例签发、签发时间在八小时内且用户属于当前 OIDC issuer 的会话。没有配置 OIDC 时拒绝外部请求。网关必须使用独立地址，禁止与维护通道共用源地址或对外转发维护通道。未设置该变量时保留原登录选择。身份平台和应用都应限制准入并严格映射角色。

变更按以下顺序验收，每一步失败时保留原生产入口。

1. 固定上游提交，审阅登录处理器、页面配置、许可证状态和权限差异。仅修改原生 OIDC 路径，禁止放宽身份、令牌和角色检查。
2. 执行下方构建与隔离测试。签名测试身份应能登录，组不匹配、缺组和撤组后重登均应失败。本地同名账号独立，普通 API Key 无管理权限。以无生产凭据、无真实 Worker 的回环实例验收，不拷贝线上数据。
3. 在独立候选入口使用专属机密客户端，准确登记回调 `https://dagu.example.org/oidc-callback`（替换为实际测试域名）。保留原代理客户端。本分支在上游 state 和 nonce 基础上加入 PKCE S256，客户端应要求 PKCE。验证缺失或错误 verifier 时拒绝登录。
4. 在同一浏览器从已登录的应用进入候选，核对真实 Passkey、组、角色、退出、错误组、撤组和现有会话。撤组后按下文处理存量会话。核对两类 API Key、受限任务和备份恢复。
5. 身份平台离线时分别演练热态和冷启动。运行中的本地密码校验独立，冷启动可能因 issuer discovery 失败而中止。保留独立 SSH 和原配置，通过 SSH 恢复不含 `auth.oidc` 的已核验配置及配套环境，保持 `builtin`、原数据和签名密钥，启动后仅经受限通路验证应急登录。不可自动切换到匿名模式。
6. 通过以上验收后才评审生产工件锁、网关、备份与回退。原代理继续保护公网，撤除前须证明公网无法通过密码接口直接登录，同时确认独立应急入口可用。发布后复查调度、配置、Worker、回调和 API 权限。

以下仅示意隔离配置中的 `auth` 部分。部署时合并已有 `builtin` 配置，保留签名密钥。使用测试专属客户端和只允许服务账号读取的密钥文件。

```yaml
auth:
  mode: builtin
  oidc:
    issuer: https://id.example.org
    client_url: https://dagu.example.org
    client_id: dagu-candidate
    client_secret_file: /run/secrets/oidc-client
    scopes: [openid, profile, email, groups]
    button_label: Pocket ID
    auto_signup: true
    role_mapping:
      groups_claim: groups
      group_mappings:
        example-admins: admin
      role_attribute_strict: true
      skip_org_role_sync: false
```

## 撤组与应急恢复

身份平台撤组会阻止新授权，已经签发的 Dagu 会话仍可能有效。此分支保留 Community 用户管理限制，管理员调用账户停用接口也会收到 403。常规接入时按风险配置内置会话有效期。

需要即时撤销时，先撤销身份平台准入并限制入口，再由维护者确认全员退出及服务重启的影响。通过独立维护通道轮换 `auth.builtin.token.secret`，保留原有应用数据和独立加密密钥。身份平台离线时使用不含 OIDC 的应急配置。以原会话访问受保护资源应返回 401，再验证本地应急登录、服务账号读写权限和受限入口。恢复 OIDC 或回退程序时沿用新签名密钥，防止旧会话重新生效。单独核查并撤销需要收回的机器凭据，签名密钥轮换不会使 API Key 失效。

## 构建候选

默认分支为 `homelab/oidc`。继承的工作流保留在 `.github/upstream-workflows/`，升级前检查上游是否向 `.github/workflows/` 新增了自动触发器。

在 Fork 禁用继承的自动发布和无关工作流，检查 Actions 免费额度和存储。额度不足时停止。手动运行 [Homelab Linux amd64 candidate](.github/workflows/homelab-candidate.yml)，选择已评审的分支，在运行详情核对提交。该工作流没有发布、部署权限，候选仅保留三天。

下载并解开 Actions 工件，运行 `sha256sum -c SHA256SUMS`，与运行日志中的摘要逐项比对。核对 `BUILD.txt` 中两份提交、Go 模块和工具版本。长期保留时将二进制包、源码包、构建记录和摘要一起存入不可变发行，标签形如 `v2.27.0-homelab.2`。基础设施仓库单独评审和锁定发行来源与摘要。

## 本地复现

从同一提交的干净 Linux amd64 检出目录执行，使用 `go.mod` 指定版本、Node 22 和 `ui/package.json` 指定的 pnpm 10.13.1。复建历史候选时使用其构建记录中的精确版本。复现步骤不保证跨环境二进制逐字节相同。

```bash
set -euo pipefail
version=2.27.0-homelab.2
pnpm --dir ui install --frozen-lockfile
NODE_OPTIONS=--max-old-space-size=8192 pnpm --dir ui build
test -s ui/dist/bundle.js
cp ui/dist/* internal/service/frontend/assets/
go test -mod=readonly -count=1 ./internal/service/frontend/auth ./internal/service/frontend ./internal/service/frontend/api/v1 ./internal/service/oidcprovision ./internal/license
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false \
  -ldflags "-s -w -X main.version=$version" -o .local/bin/dagu ./cmd
go mod verify
test "$(.local/bin/dagu version)" = "$version"
sha256sum .local/bin/dagu
```

## 升级和回退

1. 从上游正式标签核对提交，保留祖先历史。审阅上游身份校验、用户存储、前端、依赖和工作流变化，再在短期分支合并上游。更新工作流的 `UPSTREAM`、`VERSION` 和本文的复现版本。已发布版本号不得复用。
2. 隔离验收管理员组登录、错误组和缺失组拒绝、只读与管理 API Key 权限、身份平台离线时的应急恢复。核验登录入口与退出行为，避免公网暴露本地密码入口。
3. 切换前保留原程序、配置、密钥和匹配备份。仅在隔离副本确认旧版兼容后回切程序。状态格式不兼容时按对应快照成套恢复，核验调度、Worker 和权限。
