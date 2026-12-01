# Consumer 来源 CIDR 授权

**Status**: accepted

## 背景

Consumer 目前只有 Bearer token 认证和域名 `allow` 授权，无法限制真实客户端的来源网络。需要增加独立的来源 CIDR 允许列表，同时保持存量 Consumer 可用，并避免把可伪造的代理头或管理后台浏览器误当成可信网络边界。

## 决定

- 每个 Consumer 可配置多条 IPv4/IPv6 来源 CIDR；空列表表示不限制来源，非空列表要求客户端 IP 命中任一网段。单个地址可使用裸 IP 或 `/32`、`/128`，保存时统一规范化网络地址并去重。
- 只使用 Cloudflare 边缘提供的 `CF-Connecting-IP`，不解析 `X-Forwarded-For`。规则非空时，缺失或非法来源 IP、未命中规则、以及持久化配置中存在非法规则都 fail closed，返回英文 403。
- CIDR 是 token 认证之后、域名 `allow` 之外的独立授权条件，不改变域名匹配语义。它覆盖全部 `/pki/v1` 端点，包括管理后台浏览器携带 Consumer token 发起的列表与签发请求；管理员 session 不构成豁免。
- CIDR 拒绝发生在现有消费者日志记录点之前，不新增拒绝审计事件，避免未授权来源刷日志。
- 非空 Consumer token 必须唯一。数据库增加部分唯一索引作为最终约束；若存量数据存在重复非空 token，迁移停止并交由人工处理，不自动轮换、合并或删除 Consumer。

## 影响

空规则保证存量外部集成升级后行为不变，但一旦配置规则，CLI、Caddy、Kubernetes 以及管理员本人都必须从允许网络访问。直接绕过 Cloudflare 的部署没有可信的 `CF-Connecting-IP`，不能启用此授权；本地测试必须显式构造该头。规范化无法修复已损坏的持久化规则，因此损坏配置选择拒绝服务而不是静默放宽权限。
