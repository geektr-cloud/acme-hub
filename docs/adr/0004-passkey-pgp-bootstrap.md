# 单管理员 Passkey 与 PGP 授权 bootstrap

**Status**: superseded by ADR 0005

**Supersedes**: [ADR 0003](./0003-acrux-auth.md)

> 本文保留单 Passkey、全局 insert-only 与已配置时匿名 pubkey 返回 404 的历史方案；当前架构见 [ADR 0005](./0005-multi-passkey-management.md)。

## 背景

ADR 0003 引入了 userpass 与可选 Cloudflare Access OIDC，但它们仍依赖共享口令、IdP 配置和额外 secret。acme-hub 只有固定管理员 `root`，不需要多用户登录；当前目标是只保留一把持久化 Passkey，并在首次部署或 Passkey 被运维删除后，用管理员已有 PGP 私钥授权重新登记。

首次登记必须同时满足两个条件：匿名访客不能绕过授权直接写入 Passkey；登记过程本身也不能先建立管理 session。认证协议继续由 `@geektr.cloud/acrux-auth` 提供，acme-hub 只负责持久化、状态门禁与协议组装。现有 `Setting` 表可以承载凭据与 session secret，不需要新表或迁移。

## 决定

### 唯一登录与协议边界

- 删除 `API_TOKEN`、userpass / `admin_password`、Cloudflare Access OIDC 及其 env。唯一管理员是 `root`，唯一登录方式是 Passkey，没有密码或 OIDC 兜底。
- 唯一 auth 信任源 env 是 `INITIAL_PUBLIC_KEY=github:geektheripper`。它是公开 PGP key source，不是 secret，只用于授权 bootstrap；真实私钥始终由管理员持有。
- `PUBLIC_ORIGIN` 继续作为 WebAuthn / PGP 同源校验与 WebAuthn `expectedOrigin` 的显式来源：生产为 `https://acme.geektr.cloud`，本地必须为 `http://localhost:5173`。不能从经 Vite 代理的请求自动推导。
- SPA 的 Passkey / PubKey helpers 与 `PubKeyClient` 只从 `@geektr.cloud/acrux-auth` 根入口值导入，公开纯类型也只从根入口导入。Worker 只从 `@geektr.cloud/acrux-auth/server` 导入 `createAuthSession`、`createPasskeyRoutes`、`createPubKeyPasskeyRoutes`、`createPubKeyResolver`。不在 acme-hub 复制或 fork WebAuthn、OpenPGP、proof message、challenge 或 signed-cookie 协议。
- session cookie 只保存 opaque identity `passkey:root`。PGP 验签或匿名 WebAuthn attestation 都不会直接建立 session；只有随后的 Passkey login verify 成功才写 session。

### 未配置时的 PGP 授权 bootstrap

1. `Setting` 中没有 `passkey_credential` 时，登录页只展示 PGP 授权 bootstrap，不展示口令、OIDC 或独立 Passkey 登录入口。
2. 浏览器通过匿名 WebAuthn `register/options` / `register/verify` 创建 attestation，并取得固定的 `root` proof message。`PubKeyClient` 只展示命令、收集 detached signature，不执行 PGP，也不代替服务端验签。
3. 管理员用 `INITIAL_PUBLIC_KEY` 对应私钥签署该 message，把 credential、message 与签名提交到 `/api/auth/pubkey/register`。服务端验签通过后才允许 acme-hub 持久化这把 Passkey。
4. 注册成功不写 session。页面转为只显示“使用 Passkey 登录”按钮；管理员再完成一次 Passkey login verify，才获得管理 session。
5. D1 提交失败时不伪造成功。浏览器可保留已创建的 credential 与 proof message 重试提交，避免重复创建凭据。

### 已配置时的登录与关闭注册

- 登录页只显示 Passkey 登录按钮。每个新 Worker isolate 都从 D1 的 `passkey_credential` 水合唯一凭据到内存；login verify 只接受这一把，不接受请求临时指定的新凭据。
- 凭据存在后，匿名 Passkey `register/options` / `register/verify` 关闭，`/api/auth/pubkey/*` 显式返回 JSON 404。不能依赖 SPA fallback，否则未匹配的 GET 可能返回 HTML 200。
- `passkey_credential` 缺失才开放 bootstrap；配置存在但损坏时 fail closed，既不开放登录，也不重新开放注册。

### 持久化与并发

复用现有 D1 `Setting` 表，不新增表或迁移。settings 对管理 API 暴露的已知 key 只剩 `renew_window_ratio`；以下两个内部 key 不进入 `KEYS`，不出现在 `GET/PUT /api/settings` 的请求或响应中：

- `passkey_credential`：单行 JSON `{id,public_key}`。登记使用原子 insert-only，已有行时绝不覆盖，因此并发注册只有一个赢家。
- `auth_session_secret`：随机 32 字节。初始化时尝试 insert；发生 conflict 后重新 select 并采用数据库中的权威值，随后按 isolate 缓存。这样不同 isolate 不会各自签发互不认可的 session。

PGP 路由使用 staging store 完成验签，不能直接污染真实 Passkey 内存 store。acme-hub 在验签通过后原子写 D1；只有 D1 成功才把赢家凭据提交到真实内存 store。并发注册输家即使已通过 staging 验签，也不能成为后续 login 接受的凭据。

两个内部值都不得写入日志或通过 settings API 回显。Passkey 公钥本身不是私钥，但仍按内部认证状态管理；`auth_session_secret` 是敏感签名密钥。

### 安全门禁与升级影响

- 所有管理端 `/api/*` 方法仍需要有效 session，包括 `GET` / `HEAD`；只有 `/api/auth/*` 下最小必要的登录、状态与 bootstrap 端点允许匿名访问，不能整组无差别放行。
- `INITIAL_PUBLIC_KEY` 与 `PUBLIC_ORIGIN` 都是部署配置。生产仍必须使用 HTTPS；本地 WebAuthn 与 `__Host-` cookie 只使用 `localhost` Secure Context，不使用局域网 IP。
- `@geektr.cloud/acrux-auth` 不替代边缘限流。生产必须通过 WAF / rate limit 保护公开登录和注册端点。
- 旧 `API_TOKEN`、userpass、OIDC 及其 cookie 全部失效。升级后必须完成 PGP bootstrap（尚无凭据时）并使用 Passkey 重新登录。

### 对外 PKI 不变

`/pki/v1` 继续独立于管理 session，使用 consumer `Authorization: Bearer <token>` 与既有 domain allow 规则。CLI、Caddy、Kubernetes operator 的 endpoint、token、证书响应、续期与审计行为均不变；本次只替换管理端认证。

## 代价与 break-glass

- 只有一把 `root` Passkey，没有用户表、凭据管理 UI、多设备轮换或登录兜底。丢失 Passkey 不会退化成密码或 OIDC 登录。
- Passkey 丢失时，管理员必须在 D1 中删除 `Setting` 表的 `passkey_credential` 行，再重启或部署 Worker 以清空 per-isolate 缓存。随后持受信 PGP 私钥重新完成 bootstrap，并用新 Passkey 登录。这是显式运维恢复流程。
- 轮换 `auth_session_secret` 同样需要在 D1 中操作并重启或部署 Worker；轮换后现有 session 全部失效。
- 正常运行依赖 D1 水合凭据与 session secret。D1 不可用或数据损坏时认证 fail closed；bootstrap 的 D1 失败需要重试。
- PGP source 是首次登记的信任根，必须妥善保管对应私钥。更换 source 不等于轮换已登记的 Passkey；凭据恢复仍须执行上述 break-glass。
