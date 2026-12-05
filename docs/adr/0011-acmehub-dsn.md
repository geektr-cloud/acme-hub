# ACMEHub DSN 单变量凭据配置

**Status**: accepted

## 背景

CLI、Caddy 与 Kubernetes 分别配置 acme-hub endpoint 和 Consumer token，复制与轮换时需要同步多个值。需要一个统一、可序列化、可脱敏的单变量凭据格式，同时不改变现有 PKI Bearer 认证协议，也不把证书域名或 Consumer 的部署策略混入凭据。

## 决定

- 正式格式为 `acmehub://<consumer-id>:<token>@<host>`。`host` 是 acme-hub 服务的 hostname、可选 port 或带方括号的 IPv6 literal，不是证书域名；正式 scheme 始终映射 HTTPS。拒绝缺失/非法凭据、额外 userinfo、path、query、fragment 与非法 percent escape。
- Consumer ID 必须是 UUID，但仅作为配置元数据。PKI 请求仍只发送现有 Bearer token，服务端不新增 ID 绑定检查。token 通过 URL userinfo percent-encoding 保留任意非空内容，解析后不做 trim。
- DSN 是完整凭据。Parse、Encode 与 round-trip 由 `acmehub-sdk` 统一实现；`String`/`GoString` 默认脱敏，错误不得回显原始 DSN 或 token。`acmehub.DSNFromEnv()` 提供可选的 `ACMEHUB_DSN` 读取与解析工具，SDK 不强制 Consumer 使用 env。
- 正式应用只承诺 HTTPS。`ACMEHUB_DEBUG_INSECURE_HTTP_DSN=true` 仅用于测试，可让 loopback DSN 使用 HTTP；不增加副协议，不把该行为作为生产配置能力。
- CLI 使用 `dsn` / `ACMEHUB_DSN`；Caddy 的 Caddyfile、JSON、YAML 与 profile env 使用对应 `dsn` 名称；Kubernetes credential Secret 可用 `dsn` 替代 `endpoint` + `token`，无需新增 CRD 字段。旧配置继续有效，同一配置层级同时提供 DSN 与 endpoint/token 时拒绝，Caddy 不同层级的既有优先级不变。
- Consumer 详情保持 masked token、Copy、Rotate，并增加独立 Copy DSN。Vite 编译时通过 `define` 注入 `PUBLIC_ORIGIN` 为 `__ACMEHUB_PUBLIC_ORIGIN__`，优先使用构建环境，未提供时回退 `wrangler.jsonc` 的公开 vars；前端按最新 Consumer 即时生成 DSN。两处都缺失有效 origin 时构建失败，不使用浏览器地址代替公开服务地址。
- Rotate 前明确提示旧 token 与旧 DSN 立即失效。成功后复制操作使用新值；非 2xx 必须作为失败显示。

## 影响

DSN 只合并凭据配置，CLI 的证书域名和 hook、Kubernetes 的证书与输出 Secret 配置仍独立。现有 endpoint/token 用户无需迁移；新 DSN 解析错误必须保持脱敏，尤其不能进入 Kubernetes status/events。SDK 的 DSN 能力发布后，Consumer 才能以真实依赖版本使用它，发布顺序沿用先 SDK 后 Consumer。
