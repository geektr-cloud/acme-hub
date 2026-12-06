# 多 Passkey 管理与日志保留

**Status**: accepted

**Supersedes**: [ADR 0004](./0004-passkey-pgp-bootstrap.md)

## 背景

ADR 0004 的单 Passkey、全局 insert-only 与 isolate 水合模型不支持多设备登记和在线吊销，凭据变更还依赖重启或部署。本决策把凭据扩展为以 D1 为权威来源的集合，同时保留固定管理员 `root`、`@geektr.cloud/acrux-auth` 协议边界与受信 PGP 授权；管理端仍无密码或 OIDC 兜底。另为消费者审计日志增加有界保留期。

## 决定

### 凭据集合与持久化

- 旧内部 Setting `passkey_credential` 继续作为一把合法凭据读取；新凭据分别存入 `passkey_credential:<id>`。复用现有 `Setting` 表，不新增表或迁移。
- 所有 `passkey_credential` 及其前缀记录，以及 `auth_session_secret`，都属于内部认证状态，不进入公开 `KEYS`，不经通用 `GET/PUT /api/settings` 回显或修改，也不写日志。
- 每次认证都从 D1 读取 legacy 与分 id 记录，构造新的内存 store。不得把 per-isolate 缓存当作凭据集合的权威来源；新增与删除跨 isolate 生效，无需重启或部署。
- 按 credential ID 合并时，同 id 同 public key 的重复写入幂等成功，同 id 不同 public key 拒绝为冲突。任一凭据记录损坏均 fail closed，不得跳过损坏记录、开放替代登录或匿名 bootstrap。
- PGP 路由通过 `completeRegistration` 完成宿主登记：包先做 proof、PGP 与凭据校验，回调再以 parsed proof 的 `username === "root"` 做门禁，依次写凭据与元数据 sidecar，全部成功后才返回 200。登记结果以 D1 写入成功为准，不使用 staging store，也不让临时内存状态成为登录接受的凭据。

### 登记与匿名门禁

- 没有任何凭据时，登录页允许匿名 WebAuthn attestation，并要求 `INITIAL_PUBLIC_KEY` 受信私钥的 detached signature 完成 bootstrap。登记本身不建立 session，随后完成 Passkey login verify 才写入 `passkey:root`。
- 已有凭据时，登录页只提供 Passkey 登录；持有效管理 session 的管理员可在设置页继续通过 WebAuthn 与 PGP 授权添加凭据。
- 已有凭据时，匿名 Passkey register 端点关闭；`/api/auth/pubkey/*` 对匿名请求显式返回 JSON 401，不再沿用 ADR 0004 的 404。响应不能落入返回 HTML 200 的 SPA fallback。
- `PUBLIC_ORIGIN`、签名 session、公开认证端点的边缘限流及 SPA/Worker 的 `@geektr.cloud/acrux-auth` 导入边界保持不变。

### 凭据管理与最后一把删除

- `GET /api/settings/passkeys` 列出凭据，`DELETE /api/settings/passkeys/:id` 删除指定凭据；两者都受有效管理 session 保护。
- 允许删除任何凭据，包括最后一把，不设置“至少保留一把”的限制。
- 删除最后一把后保留当前 session，不能自动 logout。设置页必须明确警告：退出或 session 失效后无法再用 Passkey 登录，必须通过受信 PGP bootstrap 重新登记。当前 session 仍有效时可直接在设置页添加新凭据。

### 日志保留与定时任务

- 公开 settings 在 `renew_window_ratio` 之外新增 `log_retention_days`。默认 30 天；空值或非法值回退 30，仅接受不超过 3650 的正整数。
- 现有每 3 小时 Cron 同时清理早于保留窗口的 `ConsumerLog`，通过 Drizzle 迁移新增 `ConsumerLog_createdAt_idx` 避免随日志增长持续全表扫描。证书 pull/cron 续期、预约窗口、`/pki/v1` 请求与响应、consumer token 和 domain allow 契约均不变。

## 影响与恢复

- 多设备凭据可独立登记与吊销，但允许删除最后一把也意味着管理员可以主动切断后续登录；保留当前 session 只提供恢复窗口，不代表永久授权。
- 仍有有效管理 session 时，可直接在设置页恢复凭据集合。所有 Passkey 均丢失且没有可用 session、但 D1 仍存凭据时，匿名 bootstrap 不会开放；运维须删除 legacy `passkey_credential` 与所有 `passkey_credential:<id>` 记录，再用受信 PGP 私钥 bootstrap。凭据变更无需重启。
- D1 不可用或认证数据损坏时继续 fail closed。`auth_session_secret` 的轮换规则不变；受信 PGP 私钥仍是无凭据时的恢复信任根。
