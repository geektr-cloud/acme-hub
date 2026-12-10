# AGENTS.md — acme-hub

本文件指导在 **acme-hub 目录**打开的 Claude Code。

## 项目定位

**acme-hub** 是一个真实项目：ACME 证书管理中枢。生产域名 `acme.geektr.cloud`，独立仓库 `github.com/geektr-cloud/acme-hub`。

> 它是独立仓库与独立 pnpm workspace，通过正常 semver 依赖消费已发布的 Acrux npm 包。即使本地 checkout 位于另一个仓库目录下，也不依赖上层 workspace。

技术栈：单个 Cloudflare Worker = Vue 3 SPA（`dist/` 经 `ASSETS` binding 提供）+ Hono JSON API（`/api/*`）。数据用 D1（SQLite）+ Drizzle ORM。UI 文案 zh-CN。

业务实体：`acme-accounts`（ACME 账户）、`certificates`（证书）、`consumers`（消费者 = 持 token 调用本服务的外部主体）、`dns-credentials`（DNS 服务商凭据）、`domains`（域名 + 绑定的 DNS 凭据）。

辅助模块：`settings`（全局配置，KV 表 + 默认值分层）、`logs`（消费者操作审计日志）。

领域术语见 [GLOSSARY.md](GLOSSARY.md)；架构决策见 [docs/adr/](docs/adr/)（当前为 ADR 0001–0011）。

对外接口：`pki-v1`（`POST /pki/v1/certificates/issue`）—— 供外部消费者（Caddy 等）拉取/续期证书的公开端点，脱离 `/api` 前缀，见「架构 › 对外 PKI 端点」。

## 依赖说明（重要）

acme-hub **消费**以下来自 acrux 的能力，但**不拥有、不修改**它们：

- `@geektr.cloud/acrux-core` — 前端集合 / 异步抽象层（`useCachedCollection`、`useHonoApi`、`useAsyncState`、`useValidation`）。
- `@geektr.cloud/acrux-server` — 后端路由工厂（`createCrudRoutes` 等）+ HTTP/校验辅助（`HttpErr`、`ErrorHandler`、`paramId`、`validJson`）。
- `@geektr.cloud/acrux-auth` — 唯一认证协议层。SPA 只从包根入口值导入 Passkey / PubKey transport/helper；`PubKeyClient` 从 `@/components/acrux-ui/auth` 导入，共享纯类型可使用 `@geektr.cloud/acrux-auth/pubkey-types` 窄子路径。Worker 只从 `@geektr.cloud/acrux-auth/server` 值导入 `createAuthSession`、`createPasskeyRoutes`、`createPubKeyPasskeyRoutes`、`createPubKeyResolver`。禁止 SPA 值导入 server 入口，否则会把 Hono / OpenPGP / Worker 依赖拖进前端。acme-hub 只负责 D1 持久化、凭据状态门禁与协议组装，不在本仓库 fork WebAuthn、PGP 或 session 协议。
- `@/components/acrux-ui/**`（base / display / fields / page / actions 五组与独立 auth 模块）— 通过标准 shadcn-vue CLI 从 `components.json` 配置的生产 registry 安装的**源码副本**。

其他直接依赖：`cidr-tools` 用于 Consumer 来源 CIDR 的解析、规范化与命中判断（`server/core/consumers/cidr.ts`）。

含义：

- 需要调整 acrux 的能力（新增 hook、改工厂签名、改 acrux-ui 组件行为）时，**不要在本项目里 fork 或硬改**。先确认能否用现有 API 组合解决；确实需要改 acrux 本身，就**停下来告诉用户**（这超出 acme-hub 范围，需在 acrux 项目里处理），别在本目录绕过。
- `src/components/acrux-ui/**` 是安装来的源码副本，shadcn 模型允许装后本地微调；但**优先把它们当作上游组件**，能不改就不改，要改也只做本项目必需的小适配，并在交付时说明改了什么（方便日后 registry 升级时对账）。
- `src/components/ui/**` 是本项目自己的 shadcn 基础组件，可自由增改。
- acrux-ui 的安装与升级只走 `pnpm exec shadcn-vue add @acrux/base @acrux/display @acrux/fields @acrux/page @acrux/actions @acrux/auth --overwrite --yes`（或等价的 `npx shadcn-vue add ...` 标准写法），从生产 registry 同步五组与认证 UI；不要从上层源码手工复制。本仓库不保留发布 manifest 或 `registry:build` 脚本。
- Tailwind 会自动扫描本地 `src/components/acrux-ui/**` 与 `src/components/ui/**`。npm 的 `@geektr.cloud/acrux-auth` 不含 Vue SFC，不要为其或 npm UI 添加 `@source`，也不要新增 `@geektr.cloud/acrux-ui` 直接依赖。
- acme-hub 通过正常 semver 消费已发布的 Acrux 包。本地 `pnpm-workspace.yaml` 只收录当前包并保存独立构建许可，`pnpm-lock.yaml` 独立提交；安装、构建、部署与提交都在本目录进行，不使用上层工作区的规则或 `pnpm -r` 作为 acme-hub 的发布流程。

## ACME 协议栈

证书签发依赖 **`@geektr/acme-dns01`** —— 基于 publishlab/node-acme-client 的 fork，仅支持 DNS-01 挑战，原生 fetch（无 axios），Web Crypto 密钥生成。专门为 workerd 准备。

- 入口：`import { Client, crypto, directory } from "@geektr/acme-dns01"`。
- 密钥生成：`crypto.createPrivateEcdsaKey("P-256")` / `crypto.createPrivateRsaKey()` 返回 `Uint8Array`（PEM 字节流），入库前用 `TextDecoder` 转 utf-8 字符串。
- `crypto.getPublicKey` 是 **async**（acme-client v5 是 sync，别弄错）。
- HTTP 全走 native fetch。DNS 预验证走 cloudflare-pal dig 服务直查权威 NS（`DigResolver`，`server/utils/dig-resolver.ts`），避免公共递归解析器负缓存导致 `txt-miss` 死循环。`CFPAL_ENDPOINT` 环境变量可覆盖端点（默认 `https://cloudflare-pal.geektr.cloud`）。`nodejs_compat` 仍需保留（`Buffer` 等）。

更换证书相关库时优先扩展 `@geektr/acme-dns01`，不再引入 acme-client（带 axios + node-forge，Workers bundle 膨胀 700+ KB，且默认 http adapter 在 workerd 不可用）。

## 常用命令

包管理器 **pnpm**。

- `pnpm dev` — Vite + `@cloudflare/vite-plugin`，跑真实 Worker 运行时 + 本地 D1。
- `pnpm build` — `vue-tsc --build` 类型检查 + `vite build` 并行。
- `pnpm preview` — build 后用 `wrangler dev` 跑打包产物。
- `pnpm type-check` — `vue-tsc --build`。
- `pnpm lint` — `eslint --fix` 后 `prettier --write`。
- `pnpm test` / `pnpm test:run` — vitest（纯逻辑模块）。
- `pnpm deploy` — build + `wrangler deploy`（**生产部署，确认后再执行**）。
- `pnpm cf-typegen` — 由 `wrangler.jsonc` 重生成 `worker-configuration.d.ts`（勿手改该文件）。

**改完代码必跑 `pnpm type-check` + `pnpm lint`，通过后再交付。**

## 架构

### 单 Worker：SPA + API

`server/index.ts` 导出 Hono `app`（+ `AppType` 供前端 RPC）。在 `/api/{auth,acme-accounts,consumers,certificates,dns-credentials,domains,settings,logs}` 挂载管理路由模块，`/pki/v1` 挂对外证书端点（脱离 `/api`），最后 `app.get("/*", ...)` 用 `env.ASSETS` 提供 SPA。错误经 `ErrorHandler`（来自 `@geektr.cloud/acrux-server`）序列化为 `{ status, error }`。

### 鉴权（`server/core/auth/`）

管理端只有固定管理员 `root`，唯一登录方式是 Passkey；无凭据时的 bootstrap 与已登录后的凭据添加都由受信 PGP 私钥授权。`@geektr.cloud/acrux-auth` 仍是唯一协议层，acme-hub 只负责 D1 持久化、状态门禁与协议组装。当前决策见 [ADR 0006](docs/adr/0006-passkey-metadata.md)（**Amends** [ADR 0005](docs/adr/0005-multi-passkey-management.md)，不是全量替代），[ADR 0004](docs/adr/0004-passkey-pgp-bootstrap.md) 仅保留历史。不得恢复 `API_TOKEN`、userpass / `admin_password`、Cloudflare Access OIDC 或其 env。

- **Session**：`createAuthSession` 的签名密钥来自内部 Setting `auth_session_secret`，cookie 只存 opaque identity `passkey:root`，不存 WebAuthn assertion、PGP 签名或私钥。secret 初始化与缓存规则见「全局配置」。
- **凭据集合**：legacy `passkey_credential` 继续有效，新凭据分别存为内部 Setting `passkey_credential:<id>`。每次认证都从 D1 构造新的内存 store，新增 / 删除跨 isolate 生效，无需重启；任一记录损坏都 fail closed。
- **认证与元数据分离**：认证 value 始终保持 `{id,public_key}`；登记元数据与可空名称另存 sidecar `passkey_credential_meta:<id>`。sidecar 不参与认证集合解析，损坏或缺失只让管理展示降级，不影响登录。legacy 凭据没有登记快照，元数据字段显示 unknown。
- **未配置 bootstrap**：没有任何凭据时，登录页只提供匿名 WebAuthn + 受信 PGP 授权流程。首个 bootstrap 不展示名称输入；注册成功不写 session，再用新 Passkey 完成 login verify 才写 session。
- **已配置门禁与添加**：登录页只有 Passkey 按钮；设置页在有效管理 session 下可继续通过 WebAuthn + PGP 添加。匿名 register 端点关闭，匿名访问 `/api/auth/pubkey/*` 显式返回 JSON 401（不是旧方案的 404），不能落到 HTML 200 的 SPA fallback。
- **登记一致性**：PGP 路由用 `completeRegistration` 接收包已校验的 credential、metadata 与 parsed proof；先用 `proof.username === "root"` 门禁，再按 credential → metadata sidecar 顺序写 D1，全部完成才返回 200。非 root 在 D1 写入前返回 403。同 id 同 public key 幂等，同 id 不同 public key 拒绝冲突；不使用 staging store、请求克隆或验签后的二次 body/proof 解析，也不让临时内存状态污染真实认证集合。
- **PGP keys 解析**：`GET /api/auth/pubkey/keys` 等待当前 per-isolate singleflight Promise 完成后返回真实结果或错误；失败后结束本次 singleflight，后续请求可重试。不得返回中间 `loading` 让前端卡住。
- **登记元数据范围**：只在登记时快照 `aaguid` / `fmt` / `counter` / `transports` / `backup_eligible`（BE）/ `backed_up`（BS）/ `device_type`。`name` 是 sidecar 的独立可空字段，可之后通过 `PATCH /api/settings/passkeys/:id` 重命名或清空，不属于 Registration Metadata。
- **信任与留存边界**：元数据只用于展示，不经 PGP 签名，不作为安全策略输入。`fmt` 为 `none`（attestation none）时，AAGUID / BE / BS / counter 不能作为厂商可信证明；C-MDS 命中也不提升其信任等级。不保存 raw attestation、`clientDataJSON`、extensions、IP 或 UA。
- **C-MDS 第二跳**：由服务端按需获取并做 per-isolate 缓存，5 秒超时或失败即回退；浏览器不直接请求第三方。只以已持久化的 AAGUID 派生厂商、型号与 icon，不持久化这些派生值；映射缺失或失败时显示 unknown 与通用图标。
- **凭据管理**：`GET /api/settings/passkeys`、`PATCH /api/settings/passkeys/:id` 与 `DELETE /api/settings/passkeys/:id` 受管理 session 保护；PATCH 只修改 Display Name。允许删除任何凭据，包括最后一把；最后删除保留当前 session、不得自动 logout，并警告退出或 session 失效后必须重新 PGP bootstrap。
- **授权范围**：所有管理端 `/api/*` 方法（含 `GET` / `HEAD`）都必须有有效 session；`/api/auth/*` 只允许最小必要的匿名登录、状态与无凭据 bootstrap 端点，不能整组无差别公开。**不采用** kitchen-sink 的匿名只读模型。
- **对外 PKI 不变**：`/pki/v1` 不在 `/api` 下，继续用 consumer Bearer token（`requireConsumer`），与 session 无关；CLI / Caddy / Kubernetes integrations 不变。
- **PUBLIC_ORIGIN 必须显式**：本地 `http://localhost:5173`，生产 `https://acme.geektr.cloud`。允许尾斜杠，使用前按 origin 规范化。用于 WebAuthn / PGP 同源校验与 `expectedOrigin`；Vite 下 Worker 看到的 origin 可能丢端口，不能依赖请求 origin。Vite 还通过 `define` 把构建环境 `PUBLIC_ORIGIN` 编译为 SPA 的 `__ACMEHUB_PUBLIC_ORIGIN__`，供 Consumer 详情生成 DSN；不能用浏览器地址兜底。
- **升级与恢复**：旧 `API_TOKEN` / OIDC cookie 全部失效。仍有有效 session 时可在设置页恢复凭据；所有 Passkey 丢失且无可用 session、但 D1 仍有记录时，须删除 legacy 与所有 `passkey_credential:<id>` 行，再用受信 PGP 私钥 bootstrap，无需重启。生产仍需 HTTPS / localhost Secure Context 与边缘限流。

**新建对外暴露的 endpoint 时**：管理端 endpoint 放 `/api/*`（自动受 auth 保护）；有意做成公开接口的，放 `/api` 之外（如 `/pki/v1`）并自带 Bearer 认证，必须显式说明并确认。

### 对外 PKI 端点（`server/core/pki/`）

对外证书供给/分发接口，非 ACME 协议（RFC 8555）——ACME 只是后端拿证书的手段，故命名为 `pki` 而非 `acme`。挂 `/pki/v1`，脱离 `/api` 前缀。三个端点，全经 `requireConsumer`（Bearer token + 来源 CIDR）鉴权：

- `GET /pki/v1/certificates` — 列表，仅元数据（`{ id, commonName, sans, notAfter, createdAt, updatedAt }`，**不含**私钥/证书材料）。
- `GET /pki/v1/certificates/lookup?domain=` — 按域名查已有证书完整材料（只读，命中才返回）。
- `POST /pki/v1/certificates/issue` — 供给：签发/续期/回缓存。body `{ domains: string[] }`，响应 `{ commonName, sans, privateKey, certificate, chain, fullchain, notBefore, notAfter }`（`commonName` = 数组首项剥 `*.`，签发证书 SAN 含全部 domains）。`Accept: text/event-stream` 时同端点返回 SSE 进度流，否则返回 JSON。

对外 API 错误信息**全英文**（管理端 UI 文案保持 zh-CN）。

- **认证**：`middleware.ts` `requireConsumer` — `Authorization: Bearer <consumers.token>` 查库定位 consumer，注入 `c.get("consumer")`。非空 token 必须唯一（`Consumer_token_uniq` 部分唯一索引，空串是允许的未配置状态）。
- **来源 CIDR 授权**：`consumers.allowCidrs` 是独立于域名 `allow` 的 IPv4/IPv6 来源允许列表，保存时由 `server/core/consumers/cidr.ts` 规范化网络地址并去重。空列表不限制来源；非空时只信任 `CF-Connecting-IP`（不解析 `X-Forwarded-For`），缺失/非法来源 IP、未命中、持久化规则非法都 fail closed 返回英文 403。它作用于全部 `/pki/v1`，包括管理后台浏览器持 Consumer token 的请求，管理 session 不豁免。CIDR 拒绝发生在日志记录点之前，不新增拒绝审计。
- **授权**：`match.ts` `allowMatch(domain, consumer.allow)` — `fulltext` 全文精确；`suffix` label 对齐后缀（`domain === pattern || domain.endsWith("." + pattern)`）；空规则拒绝；pattern 中 `*` 当普通字符。有 vitest 覆盖（`match.test.ts`）。
- **wildcard 域名**：`*.example.com` 合法，DNS-01 challenge 使用裸域名（`_acme-challenge.example.com`），`allowMatch` 按裸域名匹配 suffix 规则。
- **决策**：查同 account+commonName 最新证书。剩余寿命比例内直接回缓存；过半/过期/解析失败则续期（复用旧 privateKey+csr）；无记录则新签。缓存/续期前额外比对 SAN 集合：请求域名不是旧证书 sans 子集时强制新签（`coverage.ts`）。续期阈值来自 settings `renew_window_ratio`（默认 `config.ts` `DEFAULT_RENEW_RATIO = 0.66`），**由调用方在入口 `await getRenewWindowRatio()` 取一次注入** `decide()` / `renewAt()` / `matchCert()`——`decide.ts` 三函数保持纯（不读 DB、有单测），ratio 作参数传入。
- **执行模型**：纯 D1 + `ctx.waitUntil`（无 Cloudflare Workflow）。签发在赢得 `ResourceLock`（`server/core/resource-locks/`）的请求 handler 内跑 `runAcme`；每 attempt `runId=uuidv7()` 唯一；`CertEvent` 按 runId 隔离，SSE 按 runId tail。`certHash` 为签发去重键（同 account + 同 SAN 集合复用同一 Certificate 行）。
- **DNS-01**：`resolve.ts` `resolveDnsZone` 从 domain 逐级剥 label 匹配 `domains` 表找 zone + 绑定凭据（未注册/未绑凭据/凭据缺失 → 412）；`createDnsClient` 按 provider 分发（cloudflare / alicloud）。
- **DNS-01 ensureTxt 语义**：`ensureTxt(zone, fqdn, value, remark?)` 是**纯追加**——exact value match 则幂等返回，否则一律 `AddDomainRecord`（阿里云）/ `POST`（Cloudflare），**不 Update/PATCH**。同名多值 TXT 是 DNS 正常形态（apex + wildcard 同 FQDN 不同 keyAuth 必须并存）。`removeTxt(value)` 按值精确删除，不影响其他值。
- **签发**：`issue.ts` `runAcme` 包 `@geektr/acme-dns01` 的 `client.auto`，challenge create/remove 走 DNS client。
- **获取活动**：`certificates.lastFetchedAt`（可空）由服务端维护，不在 `create` / `upsert` body，也不在公开 PKI 元数据。只有 `lookup` 命中完整材料与 `issue` 成功返回完整材料时推进（JSON 与 SSE 均适用），元数据列表、Cron、签发本身、失败响应都不计。24h 节流：距库中当前值 ≤24h 不写库、`NULL` 或 >24h 才写，比较与写入都用数据库当前值；写裸 SQL，避免触发 `updatedAt`。提交成功响应（含 SSE `completed`）前必须同步 `confirmCertificateFetched`，行已删或写入失败则返回错误、不得报告成功。
- **SSE 事件契约（公开）**：`schema.ts` `CertEvent` 联合类型，`started` / `decision`(mode: reuse|renew|issue) / `challenge`(status: preparing|ready|cleaning) / `issued` / `completed` / `failed`。**刻意不含**内部运维信息（DNS 凭据名、provider、内部 zone 名、ACME 账户标识、certificateId）——这是对外稳定契约，扩展时勿泄露内部细节。`message`/`reason` 英文。

### 定时清理与续期（Cron + 预约窗口调度）

除 pull 触发（消费者调 `/pki/v1/certificates/issue` 时按 `decide()` 顺带续期）外，还有主动定时续期与闲置清理。Cron Trigger（`wrangler.jsonc` `triggers.crons`，`0 */3 * * *`，每 3 小时，对齐 Let's Encrypt 3h 速率窗口）→ `server/index.ts` 的 `scheduled` handler 通过 `ctx.waitUntil` 同一轮先执行 `cleanupIdleCertificates()`、再执行 `scanAndRenew()`，并独立并行按 `log_retention_days` 清理过期 `ConsumerLog`。纯 D1 + `ctx.waitUntil`，无 Queue/DO/Workflow；清理不改变续期调度或 `/pki/v1` 契约。

- **预约窗口调度**（`server/core/pki/schedule.ts`，纯函数、有单测）：负载均衡在**签发时**做，非 cron 事后现算。每天切 8 个 3h 窗口（UTC 起点 `00:00/03:00/…/21:00`，全 UTC）。`windowStart(t)` floor 归一；`pickSlot(理论renewAt, load)` 从理论时点所在窗口**倒序**（往早）遍历前 7 天（`LOOKBACK_WINDOWS=56`）挑负载最小窗口，平局取最晚（最靠近理论时点）。只向早移 → 续得更早、离过期更远。
- **唯一写入点**：`certificates.renewAt`（窗口对齐 ISO 时间戳，nullable，有 `Certificate_renewAt_idx` 索引）**只在 `runIssue` 落库那步计算 + 写入**（`loadWindowOccupancy` 查窗口占用 → `pickSlot`）。pull 与 cron 共用此路径 → 两条路自动一致；pull 提前续期后 `renewAt` 自动刷新到未来窗口。**严禁在别处重算 `renewAt`**（否则续过的行窗口停在过去，cron 反复重挑）。
- **`scanAndRenew`**（`server/core/pki/cron.ts`）：只查 `renewAt IS NOT NULL AND renewAt <= now AND certificate != '' AND acmeAccountId != NULL`，按 `renewAt` 升序取前 `MAX_RENEW_PER_RUN`（10）张，逐张 `try/catch` 隔离续期。`renewAt IS NULL` 的行忽略（正常流程新签发都经唯一写入点带上 `renewAt`，无回填逻辑）。
- **并发安全**：cron 续期复用 pull 的 `ResourceLock`——每张先 `acquire` 域名锁，拿不到（正被 pull 或另一 cron 占用）即跳过、不等待。调 `runIssue` 省略 `emit`（`CertEvent` 仍写，无实时推流）。
- **限量结转**：单轮超 `MAX_RENEW_PER_RUN` 的行 `renewAt` 仍在过去，下轮自然接续。这是超载优雅降级阀，勿绕过。承载：串行约 60s/张、10 张/轮，实际舒适 1000-2000 张；超此规模再演进（预约调度层不变，只换执行出口）。
- **闲置证书清理**（`pki/cleanup.ts`）：同一轮在 `scanAndRenew()` 之前最多清理 `MAX_CLEANUP_PER_RUN`（50）张，闲置基准 `COALESCE(lastFetchedAt, createdAt)`（`Certificate_lastActivity_idx` 索引）严格早于 `certificate_reclaim_wait_days` 截止点，最久未用优先，余量下轮结转。逐张取与签发/续期相同的域名锁，拿不到即跳过；`DELETE` SQL 再次核对闲置条件，避免查询后被获取仍误删。只硬删除本地 `Certificate` 行与私钥，不调用 CA 吊销、不删 CLI 文件 / Caddy 缓存 / Kubernetes Secret，后续真实 issue 可重签。上线前已存在且按 `createdAt` 超阈值的行立即符合条件，无回填或宽限期。
- **本地触发 cron**：`@cloudflare/vite-plugin` 下 `/__scheduled` 会命中 SPA fallback**不触发** scheduled，须用 `curl "http://localhost:<port>/cdn-cgi/handler/scheduled?cron=0+*/3+*+*+*"`。

### 全局配置（`server/core/settings/`）

KV 配置表 `Setting`（`key` 主键 + `value`）同时保存公开业务配置与认证内部状态。公开业务配置只存**被显式覆盖**的值，空/无记录 = 未设置；读取时套默认值（settings 覆盖 → 默认），页面忠实反映是否覆盖默认。管理端 `GET/PUT /api/settings` 受 auth 保护，且只能读写公开已知 key。

- 目录**非标准三件套**：`schema.ts`（公开已知 key 常量 `KEYS` + zod 对象 schema，key-value 表不与 API 对象 1:1，故**不做 `assert<Equals>` 行漂移断言**）+ `service.ts`（读写 + 分层默认，server-only）+ `routes.ts`（手写 `new Hono()`，非 CRUD）+ `index.ts`（`export * as setting from "./schema"`）。
- 公开已知 key `renew_window_ratio`：默认 `pki/config.ts` `DEFAULT_RENEW_RATIO = 0.66`，`getRenewWindowRatio()` 校验 finite/>0/<1 才用，否则回退。
- 公开已知 key `log_retention_days`：默认 30 天；空 / 非法回退 30，仅接受正整数且上限 3650。现有每 3 小时 cron 按它清理过期 `ConsumerLog`。
- 公开已知 key `certificate_reclaim_wait_days`：证书回收等待天数，默认 180；空 / 非整数 / 超出 1–3650 一律回退 180，**没有禁用值**。`pki/reclaim.ts` `parseCertificateReclaimWaitDays()` 解析，`getCertificateReclaimWaitDays()` 供 cron 闲置清理读取。
- 内部凭据 key：legacy `passkey_credential` 与每个新凭据的 `passkey_credential:<id>`，均保存单行 JSON `{id,public_key}`；每次认证从 D1 读取完整集合，不使用全局 insert-only 或 per-isolate 权威缓存。
- 内部元数据 sidecar：`passkey_credential_meta:<id>` 保存登记快照与可空 Display Name，和认证 value 分离；它只服务管理展示，损坏或缺失不得影响登录。
- 内部 key `auth_session_secret`：随机 32 字节，insert conflict 后 select 数据库权威值并做 per-isolate 缓存；session 签名使用此值，不依赖 env secret。轮换需 D1 操作并重启 / 部署，现有 session 全部失效。
- 所有内部认证 key（含动态 `passkey_credential:<id>` 与 `passkey_credential_meta:<id>` 前缀）都**不进入公开 `KEYS`**，不被通用 `GET/PUT /api/settings` 回显或修改，不写日志；复用现有 `Setting` 表，无需新表或迁移。
- **默认值单一来源**：`DEFAULT_RENEW_RATIO` 只在 `pki/config.ts` 定义，`settings/service.ts` import 复用，勿再本地复制。

### 消费者操作日志（`server/core/logs/`）

审计消费者对外调用。表 `ConsumerLog`（`id`/`consumerId`/`acmeAccountId`/`event`/`description`/`createdAt`，追加写、不可变、无 `updatedAt`）。`event` 是英文机读 code（`certificate.list` / `certificate.issue`），`description` 是 zh-CN 人读文案（内部管理端，非对外契约）。管理端只读 `GET /api/logs?page&limit&consumerId&account`（受 auth 保护）。

- 目录**非标准三件套**：`schema.ts`（列表项 / facets / 筛选解析 / 展示 helper）+ `service.ts`（`recordLog` 追加 + `listLogs` offset 分页 + 筛选 + facets）+ `routes.ts`（手写只读列表，`clampLimit`）+ `index.ts`（`export * as log`）。**不套 CRUD 工厂**（工厂强制 create/upsert schema，read-only 不合适）。
- **记录点 = 两个 `/pki/v1` 端点**（`pki/routes.ts` handler 内，用 `c.executionCtx.waitUntil(recordLog(...))` 异步写，不阻塞主响应、失败不影响 PKI 主流程）：`GET /pki/v1/certificates` → `certificate.list`；`POST /pki/v1/certificates/issue` → `certificate.issue`（description 含域名）。`lookup` 不记录。
- **事件时账户关联**：`acmeAccountId` 在记录时快照 Consumer 当前绑定（`consumer.acmeAccountId ?? ""`），以后改绑不回写。`NULL` = 功能上线前的历史未知，空串 = 事件发生时明确未绑定，两者不可合并，也不得按当前 Consumer 关系推测回填。
- **列表与筛选**：列表按事件时 `acmeAccountId` leftJoin 当前 ACME 账户名——改名显示新名、账户删除显示「（已删除）」、事件时未绑定显示「未绑定」。`consumerId` / `account` 筛选可清空单选，同时设置按 AND；`account` 接受 `unknown` / `unbound` / 账户 ID。筛选同时作用于分页列表与 `count()`，不能只过滤当前页。facets 从日志中实际出现的关联 ID 生成，已删除实体仍可按 ID 筛选（「（已删除）+ 短 ID」）。
- consumer 或账户可能已删 → join 名称为 `null`，前端显示删除态不报错。
- **保留与清理**：`log_retention_days` 控制保留天数，现有每 3 小时 cron 删除过期行；`ConsumerLog_createdAt_idx` 支撑清理查询，由对应 Drizzle 迁移生成。只影响 `ConsumerLog`，不改变日志记录点或 PKI 行为。

### 每实体三件套（`server/core/<entity>/`）

```
server/core/<entity>/
  schema.ts   ← zod 4 schema + drizzle 类型 assert + newItem + api schema（前后端共用）
  routes.ts   ← Hono 路由（server-only，import @server/db）
  index.ts    ← export * as <entity> from "./schema";   （client-safe barrel）
```

**铁律：`index.ts` 绝不可 re-export `routes.ts`** — 否则把 `cloudflare:workers` 拖进 SPA bundle。路由在 `server/index.ts` 里走显式 `@server/core/<entity>/routes` 路径导入。

`schema.ts` 结构：字段定义 → 基础 `z.object`（与 drizzle `$inferSelect` 1:1）→ `assert<Equals<...>>`（tsafe，漂移即编译失败）→ `export type` → `newItem()` 空表单初始化 → `create.body` / `upsert.body`（omit id+时间戳）。

`routes.ts` 用 `@geektr.cloud/acrux-server` 工厂（注入 `db`）：

```ts
import { desc } from "drizzle-orm";
import { db, schema } from "@server/db";
import { createCrudRoutes } from "@geektr.cloud/acrux-server";
import * as certificateSchema from "./schema";

export const certificateRoutes = createCrudRoutes({
  db,
  table: schema.certificates,
  create: certificateSchema.create.body,
  upsert: certificateSchema.upsert.body,
  notFound: "Certificate not found",
  orderBy: (t) => [desc(t.createdAt)],
});
```

非标准 endpoint 手写 `new Hono()`，错误 `throw HttpErr(status, msg)`。

**写路径有副作用 / 默认字段注入**：用 `@geektr.cloud/acrux-server` 工厂的生命周期 hook，不要拆出工厂。可用 hook（均接 `CrudBaseOptions`）：

- `beforeCreate(data, db)` / `beforeUpdate(id, data, db)` — 写库**前**。返回 `Partial<TCreate>` 浅合并入写库 payload（用于注入 token、tenantId、`creds` 这类默认/派生字段）；返回 `void` 则不改 payload；抛错则中止。
- `afterCreate(row, db)` / `afterUpdate(row, db)` / `afterDelete(row, db)` — 写库**后**事后副作用。
- `beforeDelete(id, db)` — 删除前级联清理 / 置空悬挂引用。
- 三个列表工厂额外有 `serialize(rows) => Out[]`：批量后处理列表行（join 富化等，签名批量以避免 N+1）。

例：`server/core/acme-accounts/routes.ts` 仍手写 6 端点（早期工厂无 `beforeCreate` 时的遗留写法，写路径落库前调 `ensureRegistered` 生成/注册密钥对）。等效折叠：

```ts
export const acmeAccountRoutes = createCrudRoutes({
  db,
  table: schema.acmeAccounts,
  create: acmeAccountSchema.create.body,
  upsert: acmeAccountSchema.upsert.body,
  notFound: "ACME account not found",
  orderBy: (t) => [desc(t.createdAt)],
  beforeCreate: async (data) => ({ creds: await ensureRegistered(data) }),
  beforeUpdate: async (_id, data) => ({ creds: await ensureRegistered(data) }),
  beforeDelete: async (id, db) => {
    await db
      .update(schema.consumers)
      .set({ acmeAccountId: null })
      .where(eq(schema.consumers.acmeAccountId, id));
    await db
      .update(schema.certificates)
      .set({ acmeAccountId: null })
      .where(eq(schema.certificates.acmeAccountId, id));
  },
});
```

新实体直接用工厂 + hook；不要新写"例外"的手写 6 端点。**真正必须手写的场景**：非 JSON 请求 / 响应（multipart、二进制、Range、SSE）、非 CRUD 形态（webhook、批处理、代理）。这些用 `crudBase` 续接或裸 `new Hono()`，复用 `paginatedList` / `cursorList` / `paramId` / `HttpErr` / `clampLimit` / `validJson` 等 primitives。

### 前端（`src/`）

- `main.ts` 接 Pinia、Vue Router、`vue-final-modal`。
- 别名：`@/*` → `src/*`，`@server/*` → `server/*`。**`src/` 里只能 `import type` from `@server/*`**，值导入会把 `cloudflare:workers` 拖进 SPA bundle。
- API：`client = hc<AppType>("/")`（`@/utils/api`），调用包一层 `useHonoApi`。
- 实体类型从 `@server/core/<entity>` namespace 取（`<entity>.<Entity>`、`<entity>.upsert.body`、`<entity>.newItem`）。
- 路由守卫查 `useAuthStore().authenticated`，未登录跳 `/login?next=`。`rpc()` 遇 401 也跳 `/login?next=`。
- 登录页从 `@geektr.cloud/acrux-auth` 根入口使用 Passkey / PubKey transport/helper，并从 `@/components/acrux-ui/auth` 使用 `PubKeyClient`，不复制 WebAuthn / PGP 协议。无凭据时只展示 PGP 授权 bootstrap，首个 bootstrap 不展示名称输入；注册成功不写 session，随后 login verify 才建立 `passkey:root` session。已有凭据时登录页只提供 Passkey 登录，设置页负责 session 保护下的添加、列表、重命名与删除；删除最后一把时保留当前 session 并展示恢复警告。
- 设置页使用“通用”与“Passkey”页内 tabs，默认“通用”；隐藏 panel 保持挂载，切 tab 不卸载或重置内容。Passkey 专用展示组件默认呈现名称、厂商与型号等易读信息，Eye 按钮展开全部登记字段；unknown 与通用图标是正常降级状态，不是认证错误。
- Consumer 详情保留 masked token、Copy 与 Rotate，并提供独立「复制 DSN」；DSN 按最新 Consumer 和编译期 `__ACMEHUB_PUBLIC_ORIGIN__` 即时生成，只作为复制按钮输入，不写入页面文本、store、日志或 D1，也不发送给 PKI。Rotate 前必须警告旧 Token 与旧 DSN 立即失效；成功后复制使用新值，非 2xx 必须显示失败。
- 实体 Editor 用 `@/components/acrux-ui/actions` 的 `FormShell` 承载原生提交、`issues.validate`、`submit` 与保存状态，只有成功才发出 `close`；保存失败留在表单并用 display 组的 `Notice` 展示。表单宽度用 `w-full max-w-2xl`，不要恢复固定 `w-2xl`。

### Store（`src/stores/<entity>.ts`，一行式）

```ts
import { certificate } from "@server/core/certificates";
import { useHonoApi, useCachedCollection } from "@geektr.cloud/acrux-core";
import { client } from "@/utils/api";
import { defineStore } from "pinia";

export const useCertificateStore = defineStore("certificates", () =>
  useCachedCollection({
    newItem: certificate.newItem,
    maxAge: 30_000,
    fetchFn: useHonoApi(() => client.api.certificates.$get()),
    removeFn: useHonoApi((id: string) =>
      client.api.certificates[":id"].$delete({ param: { id } }),
    ),
    upsertFn: useHonoApi((json: certificate.Certificate) =>
      client.api.certificates.$put({ json }),
    ),
    upsertSchema: certificate.upsert.body,
  }),
);
```

hook 返回**元组**（非对象访问器）：`const [items, status, refresh] = useAll()`、`const [form, issues, status, submit] = useUpsert(idRef)`。

## 集成（`integrations/`）

acme-hub 的**外部消费者**实现，各自独立 Go 项目，通过公开 `/pki/v1` 端点消费证书，**不属于 acme-hub 本体**（不在 `server/`、`src/` 内，改本体能力时勿动这些，反之亦然）。

- **`integrations/acmehub-sdk/`** — 共享 Go module（`github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk`，Go 1.24、standard-library-only）。统一拥有 DSN grammar、`ParseDSN` / `EncodeDSN`、round-trip 与 redaction；`DSNFromEnv()` 是可选 helper，读取并解析 `ACMEHUB_DSN`。唯一业务 operation 仍是 JSON `POST /pki/v1/certificates/issue`：统一 endpoint policy、专用代理、禁止 redirect、bounded HTTP/error handling、Certificate Material 校验与 cache metadata parsing。既有 `Client.Issue(ctx, endpoint, token, domains)` 和 `Config` transport 配置不变，endpoint/token 仍随 Issue 调用传入；SDK 不拥有 Consumer 配置、续期、重试、缓存、SSE、list/lookup 或 Consumer 生命周期。除上述 DSN helper 外不读 env：`ParseDSN` / `EncodeDSN` 只额外读取 test-only `ACMEHUB_DEBUG_INSECURE_HTTP_DSN`，`New` / `Client.Issue` 不读 env。决策见 [ADR 0010](docs/adr/0010-shared-acmehub-sdk.md) 与 [ADR 0011](docs/adr/0011-acmehub-dsn.md)。
- **`integrations/acmehub-cli/`** — 证书拉取 CLI（Go，module `github.com/geektr-cloud/acme-hub/integrations/acmehub-cli`）。通过 `acmehub-sdk` 拉证书，支持文件输出 / Unix socket / 本地 HTTP server 模式。凭据可用 `dsn` / `ACMEHUB_DSN`，旧 `endpoint` + `token` 配置继续有效；同一配置来源同时提供 DSN 与任一旧字段时拒绝。发布到 GitHub Releases（goreleaser，6 平台产物）。
- **`integrations/caddy/`** — Caddy `tls.get_certificate` 插件（Go，module `github.com/geektr-cloud/acme-hub/integrations/caddy`）。跳过 CertMagic 的 ACME 流程，握手时通过 `acmehub-sdk` 拉证书并传播 handshake context，用 `fullchain + privateKey` 建 `tls.Certificate`，按 SDK 返回的 `MaxAge` 做本地 TTL cache，续期决策全交 acme-hub。Caddyfile / JSON / YAML 使用 `dsn`，profile env 使用 `CADDY_ACMEHUB_DSN`、`CADDY_ACMEHUB_DEFAULT_DSN` 或 `CADDY_ACMEHUB_<UPPER>_DSN`；对应旧 endpoint/token 配置继续有效。同一来源混用 DSN 与 endpoint/token 时拒绝，不同来源的既有优先级不变。发布到 GitHub Releases（xcaddy 交叉编译，4 平台产物）。
- **`integrations/kubernetes/`** — Kubernetes operator **acmehub-syncer**（Go，module `github.com/geektr-cloud/acme-hub/integrations/kubernetes`，kubebuilder + controller-runtime）。通过本地 `internal/acmehub` adapter 组合 credential Secret、endpoint allowlist 与 `acmehub-sdk`，再把证书同步进集群 TLS Secret，供 Ingress/Gateway 引用。k8s 本质是 acme-hub 的又一个 consumer，与 Caddy 插件同心智。
  - 三个 CRD（group `acme.geektr.cloud/v1alpha1`）：`ClusterACMEHubConsumer`（cluster-scoped，token Secret 恒在 `--cluster-resource-namespace`，默认 `acmehub-system`）、`ACMEHubConsumer`（namespaced）、`ACMEHubCertificate`（namespaced，声明 `domains` + `consumerRef` + `secretName`）。
  - Consumer spec 只存 `secretRef`；被引用的 credential Secret 可只存 `dsn`，或继续存旧 `endpoint`（非敏感）+ `token`，无需新增 CRD 字段（ADR 0001）。同一 Secret 同时提供 `dsn` 与任一旧 key 时拒绝；`ACME_HUB_ALLOWED_ENDPOINTS` 在 DSN 展开为 origin 后、发送请求前检查。
  - reconcile：解析 consumer → 调 issue → 幂等写 `kubernetes.io/tls` Secret（用 `fullchain`）→ ownerRef 级联 GC → 按证书寿命 **0.9** 触发续期（`RequeueAfter`）；失败走 **36s→3h** 指数退避 RateLimiter。
  - 发布：镜像 `ghcr.io/geektr-cloud/acme-hub/acmehub-syncer` 多架构（docker buildx + GitHub Actions cache）；Helm chart → GitHub Pages（`https://geektr-cloud.github.io/acme-hub`）。测试：纯逻辑单测 + envtest 集成测。
  - **安全**：issue 返回含私钥，写进 Secret = 私钥落 etcd（建议开 etcd 加密 + 收窄 RBAC）；operator 到 acme-hub 必须走 HTTPS。

**ACMEHub DSN**：正式格式为 `acmehub://<consumer-id>:<token>@<host>`；`host` 是 acme-hub 服务 hostname、可选 port 或带方括号的 IPv6 literal，不是证书域名，正式 scheme 始终映射 HTTPS。Consumer ID 必须是 UUID，但只是 non-authoritative 配置元数据；PKI 仍只发送 Bearer token，服务端不增加 ID 绑定检查。token 用 URL userinfo percent-encoding；拒绝 path、query、fragment 与额外 userinfo。DSN 是包含完整 token 的 secret，不包含证书域名或部署策略；解析错误与默认格式化必须脱敏。`ACMEHUB_DEBUG_INSECURE_HTTP_DSN=true` 只供测试让 loopback DSN 映射 HTTP，不是生产能力，也不自动放宽现有 transport policy。

**共通模型**：所有集成都是"持 DSN 或 consumer token、调 issue 端点、消费 **Certificate Material**"的外部主体。公共协议只由 `acmehub-sdk` 实现；CLI 的落盘/Hook/daemon、Caddy 的 SNI/profile/TTL cache、Kubernetes 的 credential/reconcile/Managed TLS Secret policy 都留在各自 Consumer，禁止为了相似算术再抽共享 renewal/retry/cache module。

**Endpoint 安全**：三个 Consumer 默认只接受 HTTPS，并完全禁止 redirect（配置最终 issue origin，不依赖跳转）。`ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true` 只放开 `localhost` / loopback IP literal 的 HTTP 供本地开发测试，非法值 fail closed，且不能与 `ACME_HUB_PROXY` 叠加；不得用 `InsecureSkipVerify` 代替此例外。这些 `ACME_HUB_*` transport env 由 Consumer 读取，SDK 只接收显式 policy；DSN helper 的上述两个 env 是唯一例外。

**Workspace / 发版流程**：`integrations/go.work` 永久收录四个独立 Go modules，供本地开发；CI / release 必须 `GOWORK=off` 验证真实依赖图，不提交相对路径 `replace`。tag 方案 `integrations/<dir>/v*`（Go submodule 惯例）；必须先发布 Consumer 所需的 `acmehub-sdk` 版本，再发布 Consumer。`.github/workflows/` 7 份（sdk ci + cli/caddy/syncer × ci/release），`paths` 过滤触发；SDK 与 `integrations/go.work*` 变化也要触发 Consumer CI。CI 全启用缓存（Go `setup-go` 内置 + Docker `type=gha`）。goreleaser 需临时 semver tag（workflow 自动创建 `v*` 从带前缀 tag 剥出）。

## 数据库 / Drizzle

schema 在 `server/db/schema.ts`（drizzle `sqliteTable`），类型经 `$inferSelect` / `$inferInsert` 派生。统一 `import { db, schema } from "@server/db"`。

**改 schema 流程**：改 `server/db/schema.ts` → 同步 `server/core/<entity>/schema.ts`（`assert<Equals>` 防漂移）→ `pnpm drizzle-kit generate` → `wrangler d1 execute main --local --file=drizzle/<migration>/migration.sql` → 部署前同命令 `--remote` → `pnpm type-check`。

约定：ID 用应用层生成的 UUIDv7（`uuidv7()`，时间有序）；时间戳 DB 侧生成（`strftime('%Y-%m-%dT%H:%M:%fZ','now')`，唯一给出严格毫秒 ISO 的格式）。`updatedAt` 配 `$onUpdate`（仅 `db.update()` 触发，裸 SQL 不触发）。

SQLite 注意：`ADD COLUMN ... NOT NULL DEFAULT '<lit>'` 支持；改列默认值不能原地 ALTER，迁移须 `CREATE TABLE 新 → INSERT…SELECT → DROP → RENAME` 并重建唯一索引。

## 约定

- **zod 4**：用 `z.uuid()`（非 `z.string().uuid()`）、`z.json()`（非 `z.unknown()`）；UI 里持有原始 JSON 文本的字段才用 `z.string().refine(isValidJson)`。前端表单经 Standard Schema 校验，由 `useValidation`（`useUpsert` 元组的 `issues`）暴露。
- **TS**：`noUncheckedIndexedAccess` 开启，索引访问得 `T | undefined`，处理 undefined 分支。
- **shadcn**：`shadcn-vue add` 或手改 `src/components/ui/**` 后**立刻 `pnpm lint`**，把 shadcn 的格式重写折叠掉，避免几十个文件冒出纯格式 diff。
- **Vue 组件名**多词（`vue/multi-word-component-names`，由文件名推导）；`src/components/ui/**` 被 lint ignore，故 shadcn 基础组件可单词名。
- **依赖增删**用 `pnpm add/uninstall`（同步 package.json + lockfile），别手改 package.json 再 install，除非有 CLI 表达不了的理由并说明。
- **生成文件勿手改**：`worker-configuration.d.ts`（`pnpm cf-typegen` 重生成）、`drizzle/` 迁移 SQL（drizzle-kit 生成）。
- **git**：本项目独立仓库（remote `geektr-cloud/acme-hub`）。提交/推送仅在用户明确要求时进行；新分支推送，别直接推 main。

## Wrangler bindings / env

- `DB` — D1 数据库 `main`（本地 dev 用占位 id），同时保存业务数据、公开 settings 与认证内部状态（含动态 `passkey_credential:<id>` 与 `passkey_credential_meta:<id>` key）。
- `ASSETS` — `./dist` 静态资源。
- `vars.INITIAL_PUBLIC_KEY` — 唯一 auth 信任源，固定为公开 PGP source `github:geektheripper`；不是 secret，不使用 `wrangler secret put`。用于无凭据 bootstrap 与已登录添加 Passkey 的 PGP 授权。
- `vars.PUBLIC_ORIGIN` — 必须显式：本地 `http://localhost:5173`，生产 `https://acme.geektr.cloud`。允许尾斜杠，使用前按 origin 规范化；WebAuthn / PGP 同源校验与 `expectedOrigin` 都依赖它。Vite 构建优先读取构建环境，未提供时回退 `wrangler.jsonc` 的 `vars.PUBLIC_ORIGIN`，再经 `define` 注入 `__ACMEHUB_PUBLIC_ORIGIN__`；值必须是无 userinfo/path/query/fragment 的合法 absolute HTTP(S) origin，production build 只接受 HTTPS，两处都缺失或值非法时直接构建失败。
- `vars.CFPAL_ENDPOINT` — cloudflare-pal dig 服务端点（`DigResolver` 用）。`wrangler.jsonc` 中设为空串（类型占位），`.dev.vars` 覆盖实际值（不设则用默认 `https://cloudflare-pal.geektr.cloud`）。注意代码中必须用 `||` 而非 `??` 做 fallback（空串不是 nullish）。
- 不再配置 `API_TOKEN` 或 Cloudflare Access OIDC env。session secret 是 D1 内部 Setting，不是 Wrangler secret。
- 加 binding：改 `wrangler.jsonc` → `pnpm cf-typegen` 刷新 `worker-configuration.d.ts`。不要把 secret 真实值写进仓库或日志。
