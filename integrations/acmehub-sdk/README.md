# acmehub-sdk

`acmehub-sdk` 是 ACME Hub Consumer 共用的 Go module。它提供 ACMEHub DSN 的解析、编码与脱敏，以及唯一的业务操作证书 issue：统一传输与 endpoint policy、响应解码、Certificate Material 校验和 cache metadata。它不会实现 Consumer 的续期、重试、缓存或部署策略。

- Module：`github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk`
- Package：`acmehub`
- Go：1.24
- Dependencies：仅标准库

## DSN ownership

`DSNConfig` 把 Consumer ID、Consumer token 和服务 origin 合并为完整凭据配置。`ConsumerID` 只是配置元数据；PKI 请求仍只发送现有 Bearer token，服务端不增加 ID 绑定检查。DSN 不包含证书域名、输出位置、续期、代理或部署策略。

DSN 的 grammar、验证、percent-encoding、round-trip 与 redaction 全部由本 package 的 `ParseDSN` / `EncodeDSN` 实现。Consumer 可以自行保存字符串，也可以选用 `DSNFromEnv`；SDK 不要求所有 Consumer 使用环境变量。

既有 `Config` 仍是 `New` 的 HTTP transport 配置；`DSNConfig` 是独立的凭据配置。`Client.Issue(ctx, endpoint, token, domains)` 签名与行为保持兼容。

## Grammar（正式语法）

唯一正式形式：

```text
acmehub://<consumer-id>:<token>@<host>
```

ABNF 风格定义：

```text
dsn         = "acmehub://" consumer-id ":" token "@" authority
consumer-id = UUID                  ; 8-4-4-4-12，十六进制大小写均可，按原样保留
token       = *token-char           ; percent-decode 后必须非空
token-char  = unreserved / sub-delims / pct-encoded
authority   = hostname [ ":" port ] / "[" IPv6address "]" [ ":" port ]
hostname    = DNS-hostname / IPv4address
port        = 1*DIGIT               ; 数值范围 1–65535
```

完整约束：

- 只有小写 `acmehub` scheme，没有 `http` / `https` / 其他 alternate scheme。
- userinfo 必须恰好有一个原始 `:` 和一个原始 `@`。token 中的 `:`、`@`、`/`、`?`、`#`、`%`、空白、Unicode 与其他任意字节使用 URL userinfo percent-encoding；`+` 保持字面加号，不按 query 规则转为空格。
- 任意非空 token 都可保留，包括解码后只有空白的 token。只 trim 整个 DSN 的外层空白；不会 trim 解码后的 Consumer ID 或 token。非法或截断的 percent escape 一律拒绝。
- `host` 是服务地址，不是证书域名。支持 ASCII DNS hostname、IPv4、带方括号的 IPv6，以及可选 port。IPv6 不得省略方括号或使用 zone。DNS label 只允许字母、数字和内部 hyphen；支持单标签 `localhost` 与末尾 root dot。
- port 不得为空、带符号、非数字、为零或超过 65535。前导零会规范化，例如 `08443` 变成 `8443`。
- 拒绝所有 path（包括末尾 `/`）、query（包括空 `?` 和未知参数）、fragment（包括空 `#`）、额外 userinfo 与缺失/空 delimiter。
- DNS hostname 转小写，IPv4/IPv6 与 port 转成标准形式。未指定 port 时保持省略；没有 alternate scheme、query alias 或 configurable default port。

## Parameters / Configuration

| DSN 部分 | `DSNConfig` 字段 | 必需 | 映射与范围 |
| --- | --- | --- | --- |
| `<consumer-id>` | `ConsumerID string` | 是 | UUID；只作配置元数据 |
| `<token>` | `Token string` | 是 | percent-decode 后的任意非空字符串；secret |
| `<host>` | `Endpoint string` | 是 | 规范化服务 origin，例如 `https://acme.geektr.cloud`；无 path/query/fragment |

`Endpoint` 可直接传给现有 `Client.Issue`。生产解析始终生成 `https://host`。唯一的 test-only scheme 例外见下文。

## Usage（解析、编码与环境变量）

```go
config, err := acmehub.ParseDSN(
	"acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud",
)
if err != nil {
	return err
}
fmt.Println(config.Endpoint)
fmt.Println(config)          // String：脱敏
fmt.Printf("%#v\n", config) // GoString：脱敏

// Output:
// https://acme.geektr.cloud
// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
```

`MustParseDSN` 适用于进程启动时的静态可信配置，错误时 panic；其他路径使用返回 error 的 `ParseDSN`。package 不调用 `log.Fatal` 或 `os.Exit`。

`EncodeDSN(config)` 是显式生成**完整 secret** 的操作，返回 `(string, error)`。它验证手构造的 `DSNConfig`，规范化 Endpoint，并把渲染结果再次按 Parse 语义验证。不要把返回值写入日志：

```go
encoded, err := acmehub.EncodeDSN(acmehub.DSNConfig{
	ConsumerID: "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192",
	Token:      "s3cr3t",
	Endpoint:   "https://acme.geektr.cloud",
})
if err != nil {
	return err
}
roundTrip, err := acmehub.ParseDSN(encoded)
if err != nil {
	return err
}
fmt.Println(roundTrip.String())

// Output:
// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
```

`DSNFromEnv()` 读取并解析 `ACMEHUB_DSN`。变量不存在时可用 `errors.Is(err, acmehub.ErrDSNNotSet)` 区分；变量存在但为空或非法时返回 `ErrInvalidDSN` 类别，而不是“未设置”。

上述用法在 `dsn_example_test.go` 中有带精确 `Output` 的可执行 Go examples。

## SDK mapping（现有 Client.Issue）

不需要新的 client module 或业务操作。解析后把两个字段传给现有方法，domains 仍由 Consumer 独立提供：

```go
dsn, err := acmehub.ParseDSN(
	"acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud",
)
if err != nil {
	return err
}
client, err := acmehub.New(acmehub.Config{})
if err != nil {
	return err
}
certificate, err := client.Issue(
	context.Background(),
	dsn.Endpoint,
	dsn.Token,
	[]string{"example.com", "*.example.com"},
)
if err != nil {
	return err
}
_ = certificate // Fullchain / PrivateKey 保持原始 PEM。
```

`Client` 可复用且支持并发；调用方必须传播自己的 context。`Config.Timeout` 为零时使用 120 秒；`Config.Proxy` 支持 `http`、`https`、`socks5`，不会修改全局 transport。

## Round-trip 与 Redaction

- 对有效配置，`ParseDSN(EncodeDSN(config))` 保留 Consumer ID、完整 token 与规范化 Endpoint 的语义。
- `String()` 与 `GoString()` 把 token 固定替换为 `xxxxx`，包括 `fmt.Sprintf("%#v", config)`；不会修改原配置。
- 即使手构造配置非法，`String()` 也不会 panic，且不会泄露 token 或 Endpoint 内非法嵌套的 userinfo secret。
- 只有 `EncodeDSN` 返回包含 token 的完整 DSN。错误文本只描述字段和可接受形式，不回显原始 DSN 或 token。

## Errors（sentinel errors）

所有 DSN 结构/字段错误都可匹配 `ErrInvalidDSN`；更具体的 sentinel 同时 wrap 它。每行的字面示例均有对应 `errors.Is` 行为测试。

| Sentinel | 触发条件与示例 |
| --- | --- |
| `ErrInvalidDSN` | URI 结构、scheme、path/query/fragment 或 endpoint policy 非法；例如 `https://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token@acme.geektr.cloud` |
| `ErrDSNNotSet` | 调用 `DSNFromEnv` 时 `ACMEHUB_DSN` 不存在；空值不属于此类 |
| `ErrInvalidConsumerID` | Consumer ID 不是 literal UUID；例如 `acmehub://not-a-uuid:token@acme.geektr.cloud` |
| `ErrInvalidToken` | token 为空或 userinfo percent-encoding 非法；例如 `acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:@acme.geektr.cloud` |
| `ErrInvalidHost` | host 缺失或非法；例如 `acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token@bad_host` |
| `ErrInvalidPort` | port 为空、零或超范围等；例如 `acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token@acme.geektr.cloud:` |
| `ErrInvalidDebugEnvironment` | `ACMEHUB_DEBUG_INSECURE_HTTP_DSN` 不是空、`true` 或 `false`；例如值 `yes` |

## Test-only insecure DSN exception

`ACMEHUB_DEBUG_INSECURE_HTTP_DSN=true` 只供测试：它让 `localhost`、`127.0.0.0/8` 与 `::1` 的 DSN 生成 `http://host` Endpoint。其他 hostname/IP 始终使用 HTTPS，DNS 解析结果不参与 loopback 判断，也不存在 alternate DSN scheme。

该变量为空或精确 `false` 时关闭；只有精确 `true` 开启。`1`、`TRUE`、`yes`、带空白的值等都返回 `ErrInvalidDebugEnvironment`，不会静默改变安全策略。`ParseDSN` / `EncodeDSN` 只额外读取这个明确的 debug 变量；`DSNFromEnv` 另外读取 `ACMEHUB_DSN`，SDK 的 `New` / `Client.Issue` 不读取环境变量。

HTTP client 仍有独立防线：测试调用方还必须显式使用 `New(Config{AllowInsecureLoopbackHTTP: true})`，否则现有 `Client.Issue` 会拒绝 HTTP。这个 debug DSN 变量不是生产能力，也不会自动放宽 proxy、redirect 或 TLS 验证。

Consumer 原有 `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true` 流程保持独立：由 Consumer 读取，再向 SDK 传入 `Config.AllowInsecureLoopbackHTTP`。它只允许 `localhost` 和 loopback IP literal，不能与 `Config.Proxy` 同时使用。

## 其他安全约束

- 直接 endpoint 仍只接受 HTTPS；拒绝 userinfo、query 和 fragment。
- 所有 redirect 都返回 `ErrRedirectBlocked`，包括同源 redirect。
- 响应最大 1 MiB；非 2xx 可通过 `APIError` 和 `ErrUnexpectedStatus` 分类。
- 证书必须与私钥匹配、处于有效期并覆盖全部请求域名；wildcard 请求要求精确 wildcard SAN。
- `Certificate` 保留完整原始材料；`MaxAge == 0` 表示未提供可用缓存时间，不表示任何统一缓存决策。

## 测试、Integration tests 与发布

```sh
GOWORK=off go test -race -shuffle=on -count=1 ./...
GOWORK=off go vet ./...
```

DSN 测试不访问网络。现有 Client 测试只使用进程内 `httptest` server；本 module 没有需要外部基础设施的 integration test 或 build tag。

使用 `integrations/acmehub-sdk/v*` 独立标记版本。Consumer 所需的 SDK tag 必须先于 Consumer release 发布；详细 workspace 与发布规则见 [integrations/README.md](../README.md)。
