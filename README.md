# acme-hub

ACME 证书管理中枢。Cloudflare Worker 单体应用，Vue 3 SPA + Hono JSON API。

生产域名：`acme.geektr.cloud`。UI 文案 zh-CN。

## 能干啥

- 管理 ACME 账户（Let's Encrypt / ZeroSSL / Google / 自定义 CA），凭据缺失时自动生成 ECDSA 密钥对并向 CA 注册账户。
- 管理证书、消费者实体与操作日志（DNS-01 签发流程基于 [`@geektr/acme-dns01`](https://www.npmjs.com/package/@geektr/acme-dns01)）。
- 管理 DNS 凭据（Cloudflare / 阿里云）与待签发域名，自动 DNS-01 签发 + 定时续期（Cron Trigger 每 3 小时、预约窗口调度）。
- 单 Worker 部署：API + SPA + D1 一把梭，无必需外部服务依赖；C-MDS 仅作可降级的 Passkey 展示富化。
- 对外 PKI 端点（`/pki/v1`）供外部消费者（Caddy / Kubernetes operator）pull 证书、自动签发/续期。

## 集成（`integrations/`）

acme-hub 的外部消费者实现，各自独立 Go module：

- **`acmehub-sdk`**（Go 1.24，仅标准库）— 三个 Consumer 共用的 issue、传输与 Certificate Material 校验 module。[→ 使用](./integrations/acmehub-sdk/README.md)
- **`acmehub-cli`**（Go）— 证书拉取 CLI，支持文件输出、Unix socket、本地 HTTP server 模式。[→ 安装](https://github.com/geektr-cloud/acme-hub/releases)
- **`caddy-acme-hub`**（Go）— Caddy `tls.get_certificate` 插件，TLS 握手时通过 SDK 拉证书。[→ 构建](./integrations/caddy/README.md)
- **`acmehub-syncer`**（Go）— Kubernetes operator，把 acme-hub 证书同步进集群 TLS Secret。[→ 部署](https://github.com/geektr-cloud/acme-hub/tree/main/integrations/kubernetes) | [Helm chart](https://geektr-cloud.github.io/acme-hub)

三个 Consumer 默认只使用 HTTPS 并拒绝所有 redirects，也都支持 `ACME_HUB_PROXY`（`http` / `https` / `socks5`），仅作用于对 acme-hub 的请求。本地 loopback HTTP 例外、永久 workspace 与发布顺序见 [integrations/README.md](./integrations/README.md)。

## 技术栈

| 层      | 选型                                                                        |
| ------- | --------------------------------------------------------------------------- |
| Runtime | Cloudflare Workers（`workerd`，`nodejs_compat` 仍需保留——`Buffer` 等）      |
| API     | Hono 4 + `@hono/zod-validator` + zod 4                                      |
| DB      | D1（SQLite）+ Drizzle ORM（`1.0.0-rc.6`）                                   |
| ACME    | `@geektr/acme-dns01`（DNS-01 only，native fetch，Web Crypto）               |
| Auth    | `@geektr.cloud/acrux-auth`（Passkey + PGP 授权 bootstrap + signed session） |
| SPA     | Vue 3 + Pinia + Vue Router + Tailwind 4 + shadcn-vue + reka-ui              |
| ID      | UUIDv7（应用层 `uuid` 包生成，时间有序）                                    |

## 跑起来

需要 pnpm 与 Node `^20.19` 或 `>=22.12`。

```bash
pnpm install
pnpm dev          # Vite + @cloudflare/vite-plugin：真实 Worker 运行时 + 本地 D1
```

首次还需建表：

```bash
pnpm exec wrangler d1 execute main --local --file=drizzle/0000_<...>/migration.sql
```

本地配置写在 `.dev.vars`（不要提交真实 secret）：

```dotenv
INITIAL_PUBLIC_KEY=github:geektheripper
PUBLIC_ORIGIN=http://localhost:5173
CFPAL_ENDPOINT=
```

- `INITIAL_PUBLIC_KEY` 是唯一 auth 信任源，指向受信管理员的**公开 PGP source**，不是 secret，应作为公开 var 配置，不使用 `wrangler secret put`。对应私钥由管理员持有，用于无凭据 bootstrap 与已登录添加 Passkey 的 PGP 授权。
- `PUBLIC_ORIGIN` 本地必须显式为 `http://localhost:5173`：Vite 下 Worker 看到的请求 origin 可能丢失端口，WebAuthn `expectedOrigin` 与 PGP 同源校验都会对不上。该值允许带尾斜杠，会按 origin 规范化；生产仍显式使用 `https://acme.geektr.cloud`。访问也请用 `localhost`，不要用局域网 IP（WebAuthn 与 `__Host-` cookie 要求 Secure Context）。
- 本地签发证书需要 cloudflare-pal dig 服务（DNS 预验证直查权威 NS）。`CFPAL_ENDPOINT` 在 `wrangler.jsonc` 中留空作类型占位，实际值通过 `.dev.vars` 覆盖（不设则用默认 `https://cloudflare-pal.geektr.cloud`）。

## 登录与 Passkey 管理

管理端只有固定管理员 `root`，唯一登录方式是 Passkey，没有 userpass、共享 `API_TOKEN` 或 Cloudflare Access OIDC 兜底。认证协议由 `@geektr.cloud/acrux-auth` 提供，acme-hub 负责 D1 持久化与状态门禁。

### 无凭据 bootstrap

没有任何 Passkey 时，登录页开放匿名 WebAuthn attestation + 受信 PGP detached signature bootstrap。验签并写入 D1 后仍**不建立 session**，必须再用新 Passkey 完成 login verify，才获得 `passkey:root` signed session cookie。PGP 路由通过 `completeRegistration` 检查 parsed proof 的 root username，并依次写凭据与元数据；登记结果以 D1 写入成功为准，不使用 staging store。首个 bootstrap 不展示名称输入，Display Name 可在登记后补设或重命名。

### 已有凭据与添加

登录页只显示 Passkey 登录按钮。legacy `passkey_credential` 继续有效，新凭据分别存为 `passkey_credential:<id>`；每次认证都从 D1 读取完整集合并构造内存 store，因此新增 / 删除跨 isolate 生效，无需重启。任一凭据记录损坏都 fail closed，不开放匿名 bootstrap 或替代登录。

已登录管理员可在设置页继续通过 WebAuthn + PGP 添加凭据。已有凭据时匿名 register 端点关闭，匿名访问 `/api/auth/pubkey/*` 返回 JSON 401（不是旧方案的 404）。同 id 同 public key 的重复登记幂等，同 id 不同 public key 拒绝冲突。

`GET /api/auth/pubkey/keys` 等待当前 per-isolate singleflight Promise，完成后再返回真实结果或错误；失败后可由后续请求重试，不再返回会让前端卡住的中间 `loading`。

### 名称与登记元数据

每把新凭据在登记时快照 `aaguid`、`fmt`、`counter`、`transports`、`backup_eligible`（BE）、`backed_up`（BS）与 `device_type`，这些字段构成完整的 Passkey Registration Metadata。`name` 是独立的可空 Display Name，不属于 Registration Metadata；可通过 `PATCH /api/settings/passkeys/:id` 在登记后重命名或清空。legacy 凭据没有登记快照，元数据字段显示 unknown。

认证 value 仍只保存 `{id,public_key}`，元数据与名称另存 sidecar `passkey_credential_meta:<id>`。sidecar 损坏或缺失只影响管理展示，不影响登录；不识别 sidecar 的旧版本回滚后仍能使用原认证 value。

这些元数据仅用于展示，不经 PGP 签名，也不用于安全策略。`fmt` 为 `none`（attestation none）时，AAGUID、BE、BS 与 counter 都不是厂商可信证明；后续 C-MDS 命中同样不能提升其信任等级。系统不保存 raw attestation、`clientDataJSON`、extensions、IP 或 UA。

厂商、型号与 icon 由服务端根据已保存的 AAGUID 按需查询 FIDO Convenience Metadata Service（C-MDS）并做 per-isolate 缓存，5 秒超时或失败即回退；这些派生值不持久化，浏览器不直接请求第三方。映射缺失或失败时显示 unknown 与通用图标。

设置页使用“通用”与“Passkey”页内 tabs，默认打开“通用”；隐藏 panel 保持挂载，切换 tab 不卸载其内容。Passkey 专用展示组件默认显示名称、厂商与型号等易读信息，点击 Eye 展开全部登记字段。

旧 `API_TOKEN`、userpass 与 OIDC cookie 均不再有效。生产需要 HTTPS，本地使用 `localhost` Secure Context；公开认证端点的边缘限流仍由部署环境负责。当前设计见 [ADR 0006](./docs/adr/0006-passkey-metadata.md)（**Amends** [ADR 0005](./docs/adr/0005-multi-passkey-management.md)，不是全量替代），[ADR 0004](./docs/adr/0004-passkey-pgp-bootstrap.md) 仅保留历史。

## 设置、日志保留与恢复

`GET/PUT /api/settings` 的公开已知 key 为 `renew_window_ratio` 与 `log_retention_days`。后者默认 30 天，空 / 非法回退 30，仅接受不超过 3650 的正整数；现有每 3 小时 cron 清理超过保留期的 `ConsumerLog`，不改变证书续期或 `/pki/v1` 契约。

现有 D1 `Setting` 表另存内部认证状态：legacy `passkey_credential`、每个新凭据的 `passkey_credential:<id>`、对应元数据 sidecar `passkey_credential_meta:<id>`，以及随机 32 字节的 `auth_session_secret`。它们均不进公开 `KEYS`，不被通用 settings API 回显或修改，也不写入日志；复用现有表，无需新增迁移。

`GET /api/settings/passkeys`、`PATCH /api/settings/passkeys/:id` 与 `DELETE /api/settings/passkeys/:id` 受管理 session 保护；PATCH 只修改 Display Name。允许删除任何凭据，包括最后一把；最后删除保留当前 session、不会自动 logout，设置页必须警告退出或 session 失效后只能重新 PGP bootstrap。

仍有有效 session 时，可直接在设置页添加新 Passkey。所有 Passkey 丢失且没有可用 session、但 D1 仍存凭据时，break-glass 需删除 legacy `passkey_credential` 与所有 `passkey_credential:<id>` 行，再持受信 PGP 私钥 bootstrap；凭据变更无需重启。没有密码或 OIDC 兜底。轮换 `auth_session_secret` 仍需 D1 操作与重启 / 部署，会使现有 session 全部失效。

## 常用命令

```bash
pnpm dev            # 本地开发
pnpm build          # type-check + vite build（并行）
pnpm preview        # build + wrangler dev（跑打包产物）
pnpm type-check     # vue-tsc --build
pnpm lint           # eslint --fix + prettier --write
pnpm test           # vitest（纯逻辑模块）
pnpm test:run       # vitest 单次
pnpm deploy         # build + wrangler deploy（生产部署）
pnpm cf-typegen     # 由 wrangler.jsonc 重生成 worker-configuration.d.ts
```

## 验证

改动后至少跑：

```bash
pnpm type-check
pnpm test:run
pnpm lint
```

本地起 `pnpm dev` 后可以快速核对鉴权边界：

```bash
curl -i http://localhost:5173/api/auth/me              # 未登录：authenticated=false
curl -i http://localhost:5173/api/consumers            # 未登录访问管理 API：401
curl -i http://localhost:5173/pki/v1/certificates      # 无 Bearer：401
curl -i -H "Authorization: Bearer <consumer-token>" \
  http://localhost:5173/pki/v1/certificates            # 有 token：200
```

Passkey 与 PGP 授权需在浏览器中验证。本地只用 `http://localhost:5173`；核对无凭据 bootstrap 不显示名称输入、已有凭据时匿名注册拒绝、设置页添加 / 重命名 / 删除、tab 切换保留隐藏 panel，以及新 isolate 立即可见凭据变更。删除最后一把后当前 session 必须保留。

## 数据库 schema 变更

```bash
# 1. 改 server/db/schema.ts + 同步 server/core/<entity>/schema.ts（assert<Equals> 防漂移）
pnpm drizzle-kit generate
# 2. 应用到本地
wrangler d1 execute main --local --file=drizzle/<migration>/migration.sql
# 3. 部署前应用到远端
wrangler d1 execute main --remote --file=drizzle/<migration>/migration.sql
```

时间戳由 DB 侧 `strftime('%Y-%m-%dT%H:%M:%fZ','now')` 生成（唯一给出严格毫秒 ISO 的格式），`updatedAt` 配 `$onUpdate`（仅 `db.update()` 触发，裸 SQL 不触发）。

## 目录结构

```
acme-hub/
├── server/
│   ├── core/
│   │   ├── acme-accounts/   schema + routes + registrar（凭据自动生成 + CA 注册）
│   │   ├── pki/             对外 PKI 端点：决策/续期/调度 + DNS 解析 + 签发 + SSE 播报
│   │   ├── auth/            多 Passkey 登录 / 登记 + PGP 授权 + signed session
│   │   ├── certificates/    证书实体
│   │   ├── consumers/       消费者实体（持 token 调 PKI 端点）
│   │   ├── logs/            消费者操作审计日志
│   │   ├── settings/        公开全局配置 + 认证内部状态（复用 KV 表）
│   │   ├── dns-credentials/ DNS API 凭据（cloudflare / alicloud）+ creds.ts 拆分 provider 形态
│   │   ├── domains/         待签发域名 + DNS 凭据绑定
│   │   └── resource-locks/  签发去重锁（D1 行锁）
│   ├── utils/
│   │   ├── dns-clients/     DNS 服务商 API 抽象（aliyun / cloudflare）+ createDnsClient
│   │   └── dig-resolver.ts  DigResolver：cloudflare-pal dig 服务直查权威 NS
│   ├── db/                  drizzle schema + db instance
│   ├── middlewares/         auth gate
│   └── index.ts             Hono app（导出 AppType 供前端 RPC）+ scheduled handler（cron 续期 + 日志清理）
├── src/
│   ├── views/<entity>/      列表页 + 详情页 + 编辑器
│   ├── stores/<entity>.ts   pinia（useCachedCollection 一行式）
│   ├── components/
│   │   ├── ui/              本项目的 shadcn 基础组件，可自由增改
│   │   └── acrux-ui/        从 @acrux 注册表安装的源码副本，按上游对待
│   └── utils/api.ts         hc<AppType>("/")
├── integrations/            外部消费者实现（独立 Go 项目）
│   ├── acmehub-cli/         CLI 工具
│   ├── caddy/               Caddy 插件
│   └── kubernetes/          K8s operator + Helm chart
├── drizzle/                 自动生成的迁移 SQL（勿手改）
├── wrangler.jsonc           bindings：DB / ASSETS；公开 vars INITIAL_PUBLIC_KEY / PUBLIC_ORIGIN / CFPAL_ENDPOINT；crons
└── AGENTS.md                给 AI 编程助手看的项目说明
```

## API 路由

所有管理端 `/api/*` 方法（含 `GET` / `HEAD`）都需要有效 session；只有 `/api/auth/*` 下最小必要的登录、状态与 bootstrap 端点允许匿名访问。401 时前端 `rpc()` 自动跳 `/login?next=`。`/pki/v1` 不在 `/api` 下，用 consumer Bearer token，与 session 无关，现有 integrations 不变。

| 实体                                        | 端点                                                           |
| ------------------------------------------- | -------------------------------------------------------------- |
| `/api/auth/passkey/status` `GET`            | 当前 Passkey 集合状态                                          |
| `/api/auth/passkey/login/options` `POST`    | 获取已配置 Passkey 集合的登录 challenge                        |
| `/api/auth/passkey/login/verify` `POST`     | 验证 Passkey，成功才写 `passkey:root` session                  |
| `/api/auth/passkey/register/options` `POST` | 无凭据可匿名 bootstrap；有凭据需管理 session                   |
| `/api/auth/passkey/register/verify` `POST`  | 无凭据可匿名 bootstrap；有凭据需管理 session，不直接写 session |
| `/api/auth/pubkey/keys` `GET`               | 获取受信 PGP keys；等待 singleflight，失败可重试               |
| `/api/auth/pubkey/register` `POST`          | PGP 验签添加；无凭据可匿名，有凭据需管理 session               |
| `/api/auth/logout` `POST`                   | 清 session cookie                                              |
| `/api/auth/me` `GET`                        | 当前登录状态                                                   |
| `/api/acme-accounts`                        | 6-endpoint CRUD；写路径触发自动注册                            |
| `/api/consumers`                            | 标准 CRUD（`createCrudRoutes` 工厂）                           |
| `/api/certificates`                         | 标准 CRUD                                                      |
| `/api/dns-credentials`                      | 标准 CRUD；删除时级联置空 domains.dnsCredentialId              |
| `/api/domains`                              | 标准 CRUD                                                      |
| `/api/settings` `GET/PUT`                   | 公开全局配置（`renew_window_ratio` / `log_retention_days`）    |
| `/api/settings/passkeys` `GET`              | Passkey 列表、登记元数据与派生展示信息（管理 session）         |
| `/api/settings/passkeys/:id` `PATCH`        | 重命名或清空 Display Name（管理 session）                      |
| `/api/settings/passkeys/:id` `DELETE`       | 删除指定 Passkey，允许删除最后一把                             |
| `/api/logs` `GET`                           | 消费者操作日志（只读）                                         |
| `/pki/v1/certificates` `GET`                | 对外：列表（不含私钥）                                         |
| `/pki/v1/certificates/lookup` `GET`         | 对外：按域名查已有证书完整材料                                 |
| `/pki/v1/certificates/issue` `POST`         | 对外：签发/续期（Bearer token 认证，可选 SSE）                 |

## 部署

```bash
pnpm deploy
```

执行 build + `wrangler deploy`。首次部署前确认：

- `wrangler.jsonc` 的 D1 占位 id 已替换为真实 id（`wrangler d1 create main`）
- 远端 D1 已应用所有迁移
- 公开 var `INITIAL_PUBLIC_KEY` 已设为 `github:geektheripper`；它不是 secret，不需要 `wrangler secret put`
- `PUBLIC_ORIGIN` 已设为 `https://acme.geektr.cloud`
- 生产入口使用 HTTPS，并已为公开 Passkey / PGP 端点配置 WAF 或边缘限流
- 管理员持有受信 PGP 私钥，并有支持 Passkey 的浏览器或设备，以便首次 bootstrap；不要再配置 `API_TOKEN` 或 Access OIDC 变量

升级后旧管理 cookie 全部失效。尚未登记 Passkey 时，首次访问只显示 PGP 授权 bootstrap；登记成功后仍需再完成一次 Passkey 登录。

## Acrux 依赖

`@geektr.cloud/acrux-core`、`@geektr.cloud/acrux-server`、`@geektr.cloud/acrux-auth` 与开发依赖 `@geektr.cloud/acrux-eslint-config` 使用正常 semver 从 npm 安装。本仓库有独立的 `pnpm-workspace.yaml` 与 `pnpm-lock.yaml`，不依赖上层 workspace。

acrux-ui 五组只通过标准 shadcn-vue CLI 从 `components.json` 配置的生产 registry 安装与升级，不从上层源码手工复制：

```bash
pnpm exec shadcn-vue add @acrux/base @acrux/display @acrux/fields @acrux/page @acrux/actions --overwrite --yes
# 或使用等价的 npx shadcn-vue add ... 标准写法
```

`src/components/acrux-ui/**` 是 CLI 写入的本地源码，会由 Tailwind 自动扫描。`src/assets/main.css` 只需为 `@geektr.cloud/acrux-auth` 的 `PubKeyClient` 及其内部 `@geektr.cloud/acrux-ui` 增加 node_modules 扫描：

```css
@source "../../node_modules/@geektr.cloud/acrux-auth/src";
@source "../../node_modules/@geektr.cloud/acrux-auth/../acrux-ui/src";
```

不要仅为样式扫描新增 `@geektr.cloud/acrux-ui` 直接依赖。`src/assets/main.css` 仍需保留 Notice 使用的 info / success / warning 语义 token。

实体 Editor 用 `FormShell` 承载原生表单提交、校验与保存状态，只在成功后关闭；保存错误与设置页错误用 `Notice` 呈现。

## License

MIT
