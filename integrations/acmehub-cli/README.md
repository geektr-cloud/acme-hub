# acmehub-cli

acme-hub 的证书拉取 CLI。调用公开的 `POST /pki/v1/certificates/issue` 取回 **Certificate Material**，然后交给本地 hook、Unix socket 或本地 HTTP server 使用。私钥只在内存中流转，不写临时文件。

Module：`github.com/geektr-cloud/acme-hub/integrations/acmehub-cli`

## 依赖

协议实现来自共享 SDK [`integrations/acmehub-sdk`](../acmehub-sdk)，声明为 `github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk v0.1.0`（无 `replace`）。endpoint policy、redirect 拒绝、响应上限、Certificate Material 校验都在 SDK 内，CLI 只保留本地续期策略（`notBefore + 0.9 * lifetime`）。

## 配置

优先级：命令行 flag > 环境变量（`ACMEHUB_` 前缀）> 配置文件。

配置文件：`/etc/acmehub-cli/config.yaml` 或当前目录 `config.yaml`。

| key         | 环境变量            | 说明                                                                     |
| ----------- | ------------------- | ------------------------------------------------------------------------ |
| `dsn`       | `ACMEHUB_DSN`       | 单变量 Consumer 凭据，格式为 `acmehub://<consumer-id>:<token>@<host>`     |
| `endpoint`  | `ACMEHUB_ENDPOINT`  | acme-hub 地址，例如 `https://acme.geektr.cloud`                          |
| `token`     | `ACMEHUB_TOKEN`     | Consumer Bearer token                                                    |
| `domains`   | `ACMEHUB_DOMAINS`   | 逗号分隔的域名，签发证书 SAN 含全部条目                                  |
| `post_exec` | `ACMEHUB_POST_EXEC` | 直接执行的命令（按空白拆 argv）                                          |
| `post_run`  | `ACMEHUB_POST_RUN`  | POSIX shell 脚本，注入 `acme` helper 访问证书材料                        |

`dsn` 与 `endpoint` / `token` 是互斥的凭据配置方式：DSN 必须单独设置，不能和任一旧字段混用；旧 `endpoint` + `token` 配置继续有效。冲突和非法 DSN 的错误不会回显原始 DSN 或 token。`domains`、`post_exec` 与 `post_run` 始终独立配置；`post_exec` 与 `post_run` 互斥，只能设置一个。

使用 DSN 的 `config.yaml` 示例（以下 UUID 与 token 均为非真实示例值）：

```yaml
dsn: "acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud"
domains: "example.com,*.example.com"
post_exec: "systemctl reload nginx"
```

Consumer 侧额外的传输相关环境变量：

| 变量                                   | 说明                                                                                                    |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `ACME_HUB_PROXY`                        | 专用代理，支持 `http` / `https` / `socks5`；空值表示不使用专用代理                                       |
| `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP` | 布尔值，仅允许对 `localhost` / loopback IP literal 使用明文 HTTP；空值为 `false`，非法布尔值直接报错退出 |

## 传输与安全

- endpoint 必须是 HTTPS；拒绝 userinfo、query 和 fragment。正式 DSN 也始终映射到 HTTPS origin。
- `ACMEHUB_DEBUG_INSECURE_HTTP_DSN=true` 只供测试，可让 loopback DSN 映射到 HTTP；实际请求仍须单独设置 `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true`，不会自动放宽现有 endpoint policy。
- 所有 redirect 都拒绝，包括同源 redirect。
- 响应体上限 1 MiB；非 2xx 返回带状态码和服务器错误文本的错误，token 不会出现在错误里。
- 明文本地例外只在 `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true` 且目标为 `localhost` / `127.0.0.0/8` / `::1` 时生效，其他主机永远不接受明文 HTTP。
- 该明文本地例外与 `ACME_HUB_PROXY` **互斥**，同时设置会在启动时失败。本地开发不要用 `InsecureSkipVerify` 代替这个例外。

## 常用命令

```sh
acmehub-cli agent                 # 取一次证书并跑 hook
acmehub-cli agent -d              # 常驻，按 90% 寿命续期，失败 36s→3h 退避
acmehub-cli sock public|private|fullchain|chain|renew-at|until-expire|pkcs12|meta
acmehub-cli debug -p 8443         # 用真实证书起 HTTPS，返回 "Hello HTTPS"
```

在 `post_run` / `post_exec` 内部，`ACMEHUB_SOCK_FD` 已注入，`acmehub-cli sock ...` 会走继承 socket 读取同一份证书快照；over-socket 调用必须串行。

## 构建与测试

```sh
go build ./...
go vet ./...
go test -race -shuffle=on -count=1 ./...
```

CI / release 使用 `GOWORK=off`，按 `go.mod` 声明的 SDK 版本解析依赖；本地开发使用 `integrations/go.work` 指向源码。
