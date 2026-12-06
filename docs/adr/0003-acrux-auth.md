# 管理端鉴权迁到 `@geektr.cloud/acrux-auth`，Access OIDC 可选

**Status**: superseded by ADR 0004

> 本文保留 userpass 与可选 Access OIDC 方案的历史记录；当前认证架构见 [ADR 0004](./0004-passkey-pgp-bootstrap.md)。

## 背景

acme-hub 现有登录是一个自写的布尔 signed cookie（`auth=ok`）：cookie 由
`API_TOKEN` 做 HMAC，登录口令则支持 settings 动态覆盖。它没有身份概念，也
无法接入 IdP，协议代码无法与其它 acrux 应用共享。acrux 已提供 source-only 的
`@geektr.cloud/acrux-auth`，包含 signed session、Cloudflare Access OIDC 路由与前端
`AuthLogin` 组件。本次只把管理端鉴权升级到该契约，同时保留 acme-hub 的
单管理员模型、动态口令和对外 PKI 的独立认证。

## 决定

- **消费边界**：SPA 只从 `@geektr.cloud/acrux-auth` 根入口值导入 `AuthLogin`、
  `sanitizeNext` 与 provider 类型；Worker 只从 `@geektr.cloud/acrux-auth/server` 值导入
  `createAuthSession`、`createOidcRoutes`、`cloudflare`。SPA 不得值导入 server
  入口，避免把 Hono / OIDC 依赖打进前端。
- **Session**：`server/core/auth/session.ts` 用
  `createAuthSession({ secret: env.API_TOKEN })`，沿用包的 `__Host-acrux_session`
  cookie 与 `s1.` 用途前缀。session 只存 opaque identity（`userpass:root`、
  `cloudflare:<sub>`），不存密码、token 或 claims。HMAC 密钥恒为
  `env.API_TOKEN`，与 settings 的 `admin_password` 解耦：改登录口令不会让现有
  session 失效，轮换 `API_TOKEN` 会让全部 session 失效。
- **userpass 保持 app-local**：不整体套 `createUserPassRoutes`。登录接口
  `/api/auth/login` 仍在 acme-hub 自己的 handler 里按请求读取
  `getAdminPassword()`（settings `admin_password` 覆盖，空则回退
  `env.API_TOKEN`），比对固定用户名 `root`，成功后用
  `session.set(c, "userpass:root")`；`/api/auth/logout` 与 `/api/auth/me`
  同样复用 session。凭据错误统一 401。这样动态口令仍由 settings 管理，不需要为
  登录流程引入额外 env。
- **授权范围**：所有 `/api/*` 方法（含 `GET` / `HEAD`）都必须有有效 session；
  `/api/auth/*` 保持公开。**不采用** kitchen-sink 的匿名只读模型——acme-hub 的
  管理数据（消费者 token、DNS 凭据、证书私钥）不适合匿名可读。
- **对外 PKI 不变**：`/pki/v1` 仍挂在 `/api` 之外，继续用 consumer
  `Authorization: Bearer <token>` 认证，不经 session 中间件。管理端鉴权升级不
  改变集成（CLI / Caddy / Kubernetes operator）的调用方式。
- **Cloudflare Access OIDC 可选**：`/api/auth/oidc`（`providers`、
  `:provider/start`、`:provider/callback`）始终挂载；仅当
  `CLOUDFLARE_ACCESS_TEAM_DOMAIN`、`CLOUDFLARE_ACCESS_CLIENT_ID`、
  `CLOUDFLARE_ACCESS_CLIENT_SECRET`、`CLOUDFLARE_ACCESS_ALLOWED_EMAIL` 四个 env
  全部非空时才注册 `cloudflare()` provider，否则 `providers` 为空、登录页只显示
  userpass。`CLOUDFLARE_ACCESS_CLIENT_ID` / `CLOUDFLARE_ACCESS_CLIENT_SECRET` 是
  secret，不在同名 `vars` 保留空串；未启用 Access 时无需创建。provider 用 Access
  for SaaS OIDC，身份取 ID token 的 `sub` 与 `email`，不是自托管 Access 的
  `Cf-Access-Jwt-Assertion`。`onSuccess` 把 identity email 小写归一后与
  `CLOUDFLARE_ACCESS_ALLOWED_EMAIL` 小写值做精确比较；不匹配跳
  `/login?error=forbidden`，不写 session。回调地址固定为
  `/api/auth/oidc/cloudflare/callback`。
- **PUBLIC_ORIGIN 必须显式**：本地 `http://localhost:5173`，生产
  `https://acme.geektr.cloud`。允许带尾斜杠，使用前按 origin 规范化。它用于
  userpass 的 Origin 校验与 OIDC 的 `redirect_uri` / token exchange。经 Vite 时
  Worker 看到的请求 origin 可能丢端口，不能依赖自动推导，否则本地回调与 Access
  登记地址不一致。
- **宿主 UI 配套**：`main.css` 同时扫描 `@geektr.cloud/acrux-auth` 与 acrux-ui 的 npm 包
  源码，并定义 Notice 使用的 info / success / warning 语义 token。实体 Editor 统一用
  registry 副本的 `FormShell` 处理原生提交、校验和失败留存，保存错误用 `Notice` 展示。
- **不采用**：静态单凭据 env 登录、Passkey、PGP 授权 Passkey。acme-hub 是单管
  理员运维工具，不做用户表、多用户绑定或凭据管理；两种登录路径（userpass 与
  可选 Access）已覆盖本地与生产。
- **旧 cookie 失效**：旧 `auth=ok` cookie 没有 `s1.` 前缀，升级后的
  `session.get` 一律拒绝；部署后所有管理员需重新登录一次。

## 代价

- Access 是可选路径：四个 env 不全时 provider 不注册，OIDC 端点仍存在但
  `providers` 为空，登录页只显示 userpass。不启用 Access 的部署不需要创建
  `CLOUDFLARE_ACCESS_CLIENT_ID` / `CLOUDFLARE_ACCESS_CLIENT_SECRET`。
- Access allowlist 只看 ID token 的 `email`，不校验 `email_verified`；邮箱变更
  需要更新 `CLOUDFLARE_ACCESS_ALLOWED_EMAIL` 并重新部署。没有多用户、角色或撤销列表。
- `CLOUDFLARE_ACCESS_ALLOWED_EMAIL` 是部署期配置，不是数据库设置；不支持页面内修改。
- session 与 OIDC transaction 共用 `API_TOKEN` 这一 HMAC secret，靠 signed
  value 的 `s1.` / `tx1.` 前缀隔离用途。没有独立的 session secret。
- `@geektr.cloud/acrux-auth` 不内置登录限流；生产需要在边缘（WAF / rate limit）限制登录端
  点，不能把这一层当成已具备。
- `__Host-` cookie 要求 Secure。现代浏览器允许 `http://localhost` 使用 Secure
  cookie，但通过局域网 IP 访问本地开发环境会失败，应始终用 `localhost:5173`。
- Access OIDC 的真实授权往返、回调 URL 与 cookie 行为仍需在部署环境验证，单
  元测试只覆盖纯逻辑。
