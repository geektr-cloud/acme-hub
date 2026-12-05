# ACME Hub integrations

四个独立 Go modules 共用 `integrations/go.work` 进行本地开发：

| Module        | 职责                                                                                                          |
| ------------- | ------------------------------------------------------------------------------------------------------------- |
| `acmehub-sdk` | DSN Parse/Encode/redaction、JSON issue、endpoint/transport policy、Certificate Material 校验与 cache metadata |
| `acmehub-cli` | 配置、落盘、Hook、socket、PKCS#12 与 daemon scheduling                                                        |
| `caddy`       | Caddyfile/profile、SNI/wildcard 解析、handshake 与 TTL cache                                                  |
| `kubernetes`  | Consumer credentials、endpoint allowlist、reconcile、requeue 与 Managed TLS Secret ownership                  |

SDK 不拥有续期、重试、缓存或部署 policy。不要把这些 Consumer 行为搬进共享 module；架构原因见 [ADR 0010](../docs/adr/0010-shared-acmehub-sdk.md)，DSN 决策见 [ADR 0011](../docs/adr/0011-acmehub-dsn.md)。

## ACMEHub DSN

正式格式：

```text
acmehub://<consumer-id>:<token>@<host>
```

`host` 是 acme-hub 服务 hostname、可选 port 或带方括号的 IPv6 literal，不是证书域名；正式 scheme 始终映射 HTTPS。`consumer-id` 必须是 UUID，但只是 non-authoritative 配置元数据：PKI 请求仍只发送 Bearer token，服务端不增加 ID 绑定检查。token 使用 URL userinfo percent-encoding；DSN 不允许 path、query、fragment 或额外 userinfo。

DSN 是包含完整 token 的 secret，不包含证书域名、输出位置或部署策略。SDK 统一拥有 `ParseDSN` / `EncodeDSN`、round-trip 与 redaction，错误不得回显原始 DSN 或 token。`DSNFromEnv()` 是可选 helper，读取并解析 `ACMEHUB_DSN`；既有 `Client.Issue(ctx, endpoint, token, domains)` 与 `Config` transport 配置不变，证书 domains 仍由 Consumer 独立提供。

Consumer 配置名称与兼容性：

| Consumer   | DSN 配置                                                                                                            | 旧配置与冲突规则                                                             |
| ---------- | ------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| CLI        | `dsn` / `ACMEHUB_DSN`                                                                                               | 旧 `endpoint` + `token` 继续有效；同一配置来源混用 DSN 与任一旧字段时拒绝    |
| Caddy      | Caddyfile / JSON / YAML 的 `dsn`；env `CADDY_ACMEHUB_DSN`、`CADDY_ACMEHUB_DEFAULT_DSN`、`CADDY_ACMEHUB_<UPPER>_DSN` | 对应旧 endpoint/token 继续有效；同一来源冲突时拒绝，不同来源的既有优先级不变 |
| Kubernetes | credential Secret 的 `dsn`，无需新增 CRD 字段                                                                       | 旧 `endpoint` + `token` Secret 继续有效；同一 Secret 混用时拒绝              |

Kubernetes 的 `ACME_HUB_ALLOWED_ENDPOINTS` 在 DSN 展开为 origin 后、发送请求前检查；DSN 不绕过 endpoint allowlist。

## 本地开发

在 `integrations/` 下使用永久 workspace：

```sh
go test ./acmehub-sdk/...
go test ./acmehub-cli/...
go test ./caddy/...
go test ./kubernetes/...
```

workspace 使用 Go 1.27.4；SDK 自身保持 Go 1.24 兼容。不要向 Consumer 的 `go.mod` 添加相对路径 `replace`。

CI 和 release 使用 `GOWORK=off`，验证发布版本组成的真实依赖图。SDK 变更必须触发三个 Consumer 的 CI。

## Endpoint policy

三个 Consumer 默认只接受 HTTPS，并拒绝所有 redirects。直接配置最终 ACME Hub origin，不依赖 HTTP→HTTPS、尾斜杠或主机规范化跳转。

本地开发和测试可显式设置：

```sh
ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true
```

该例外只允许 `http://localhost`、`http://127.0.0.0/8` 和 `http://[::1]`，不允许其他主机、TLS verification skip 或 redirects。它与 `ACME_HUB_PROXY` 互斥，防止本地 HTTP 经代理离开本机。这些 `ACME_HUB_*` transport env 由各 Consumer 解析，再以显式 `Config` 传给 SDK。

SDK 仅有明确的 DSN env 例外：`DSNFromEnv()` 可选读取 `ACMEHUB_DSN`，`ParseDSN` / `EncodeDSN` 读取 test-only `ACMEHUB_DEBUG_INSECURE_HTTP_DSN`；`New` / `Client.Issue` 不读取环境变量。debug 变量设为精确 `true` 时只允许 loopback DSN 映射 HTTP，不是生产能力，也不会自动放宽实际请求策略；测试请求仍须单独启用上述 Consumer loopback 例外。

## 发布顺序

1. 先单独落地、推送并标记 SDK，例如 `integrations/acmehub-sdk/v0.1.0`。SDK 是 library module，不需要 GoReleaser。
2. Consumer 固定到该 SDK 版本。tag 可用后，在每个 Consumer 中运行 `GOWORK=off go mod tidy`（或至少下载该 SDK version），提交补全的 `go.sum`，再用 `GOWORK=off` 完成 CI。workspace 中的本地测试不能替代这一步。
3. 分别发布 CLI、Caddy 或 Kubernetes；无需 lockstep 发布。
