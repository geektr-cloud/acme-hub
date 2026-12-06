# caddy-acme-hub

Caddy `tls.get_certificate` 插件，从 [acme-hub](https://acme.geektr.cloud) 拉取证书。跳过 CertMagic 的 ACME 流程，由 acme-hub 主导签发/续期/缓存决策。

## 安装

### Docker 镜像（推荐）

```bash
docker pull ghcr.io/geektr-cloud/acme-hub/caddy:latest
# 或指定版本
docker pull ghcr.io/geektr-cloud/acme-hub/caddy:v0.1.0
```

多架构支持：`linux/amd64`, `linux/arm64`

### xcaddy 构建

从 GitHub 安装（使用已发布的 SDK）：

```bash
xcaddy build --with github.com/geektr-cloud/acme-hub/integrations/caddy
```

发布版按 `go.mod` 拉取已发布的 `acmehub-sdk`，不需要额外的本地 SDK 替换。

本地开发（在 acme-hub 仓库根目录执行，必须同时替换两个 module，xcaddy 不会读取 `integrations/go.work`）：

```bash
xcaddy build \
  --with github.com/geektr-cloud/acme-hub/integrations/caddy=./integrations/caddy \
  --with github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk=./integrations/acmehub-sdk
```

## Caddyfile 配置

`renewal_window_ratio` 的 Caddyfile 语法需要 Caddy 2.11.0 或更高版本；当前插件构建使用 Caddy 2.11.9。它可以像下面一样放在全局 options 中作为默认值，也可以放进站点级 `tls` 块覆盖单个站点。**全局写法没有 `tls` 包装块。**

基本用法（推荐）：

```caddyfile
{
	renewal_window_ratio 0.01
}

*.example.com {
	tls {
		get_certificate acmehub
	}
}
```

使用 named profile：

```caddyfile
{
	renewal_window_ratio 0.01
}

*.example.com {
	tls {
		get_certificate acmehub @prod
	}
}
```

内联 endpoint/token（优先级最高）：

```caddyfile
{
	renewal_window_ratio 0.01
}

*.example.com {
	tls {
		get_certificate acmehub {
			endpoint https://acme.geektr.cloud
			token <bearer-token>
		}
	}
}
```

内联 DSN（完整凭据来源）：

```caddyfile
{
	renewal_window_ratio 0.01
}

*.example.com {
	tls {
		get_certificate acmehub {
			dsn acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:<bearer-token>@acme.geektr.cloud
		}
	}
}
```

内联值可与 profile 参数同时出现，但始终优先于该 profile 的 env/YAML；DSN 不会与 profile 的 endpoint/token 合并。下面也把 ratio 放在站点级 `tls` 块中，只影响这个站点：

```caddyfile
*.example.com {
	tls {
		get_certificate acmehub @prod {
			dsn acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:<bearer-token>@acme.geektr.cloud
		}
		renewal_window_ratio 0.01
	}
}
```

## JSON 配置

```json
{
  "apps": {
    "tls": {
      "automation": {
        "policies": [{
          "renewal_window_ratio": 0.01,
          "get_certificate": [{
            "via": "acmehub",
            "profile": "default"
          }]
        }]
      }
    }
  }
}
```

内联 endpoint/token：

```json
{
  "apps": {
    "tls": {
      "automation": {
        "policies": [{
          "renewal_window_ratio": 0.01,
          "get_certificate": [{
            "via": "acmehub",
            "endpoint": "https://acme.geektr.cloud",
            "token": "your-api-token"
          }]
        }]
      }
    }
  }
}
```

内联 DSN：

```json
{
  "apps": {
    "tls": {
      "automation": {
        "policies": [{
          "renewal_window_ratio": 0.01,
          "get_certificate": [{
            "via": "acmehub",
            "dsn": "acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:your-api-token@acme.geektr.cloud"
          }]
        }]
      }
    }
  }
}
```

## 配置来源（优先级从高到低）

| 优先级 | 来源 | DSN 形式 | 旧 endpoint/token 形式 |
|--------|------|----------|------------------------|
| 1 | Caddyfile / JSON 内联配置 | `dsn` | `endpoint` + `token` |
| 2 | env（无标识，仅 default） | `CADDY_ACMEHUB_DSN` | `CADDY_ACMEHUB_ENDPOINT` / `CADDY_ACMEHUB_TOKEN` |
| 3 | env（DEFAULT 标识，仅 default） | `CADDY_ACMEHUB_DEFAULT_DSN` | `CADDY_ACMEHUB_DEFAULT_ENDPOINT` / `CADDY_ACMEHUB_DEFAULT_TOKEN` |
| 4 | env（named profile） | `CADDY_ACMEHUB_<UPPER>_DSN` | `CADDY_ACMEHUB_<UPPER>_ENDPOINT` / `CADDY_ACMEHUB_<UPPER>_TOKEN` |
| 5 | YAML 顶层裸字段（仅 default） | `dsn` | `endpoint` + `token` |
| 6 | YAML profile 段 | `default.dsn` 或 `<profile>.dsn` | `default.endpoint` / `default.token` 或 `<profile>.endpoint` / `<profile>.token` |

default 的实际回退顺序为：无标识 env → DEFAULT env → YAML 顶层 → YAML `default` 段；named profile 为对应 env → 同名 YAML 段。内联配置始终先于 profile 来源。

每个来源只能选择 `dsn` 或 `endpoint` + `token`。同一来源同时提供 DSN 与任一 endpoint/token 会报冲突；旧内联配置仍要求 `endpoint` 和 `token` 同时提供。显式空 DSN、非法 DSN 或冲突都会让配置加载失败，不会继续使用低优先级来源。错误不会回显原始 DSN 或 token。

### DSN 格式

```text
acmehub://<consumer-id>:<token>@<host>
```

`consumer-id` 是 UUID，仅作配置元数据；PKI 请求仍只使用 Bearer token。`host` 是 acme-hub 服务地址，可带 port，生产环境始终映射为 HTTPS origin。token 中的 `:`, `@`, `/`, `?`, `#`, `%`, 空白或其他特殊字符必须使用 URL userinfo percent-encoding。完整 grammar 与解析规则见 [`acmehub-sdk`](../acmehub-sdk#grammar正式语法)。

插件在调用 `Client.Issue` 前把 DSN 展开为现有 `Endpoint` / `Token`，不改变 endpoint、代理、redirect 或 loopback 安全策略。

## acmehub.yaml

路径：`<Caddy AppDataDir>/acmehub.yaml`

顶层 default DSN：

```yaml
dsn: acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:your-api-token@acme.geektr.cloud
```

多 profile：

```yaml
default:
  dsn: acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token-default@acme.geektr.cloud
prod:
  dsn: acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token-prod@acme.geektr.cloud
staging:
  dsn: acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:token-staging@acme-staging.geektr.cloud
```

旧格式继续有效，例如 named profile：

```yaml
prod:
  endpoint: https://acme.geektr.cloud
  token: token-prod
```

## 端点与传输策略

插件通过 [`acmehub-sdk`](../acmehub-sdk) 调用 acme-hub。endpoint 必须是最终的 acme-hub origin（例如 `https://acme.geektr.cloud`），默认只接受 HTTPS；不依赖 HTTP→HTTPS、尾斜杠或主机规范化跳转。SDK 拒绝所有 redirect（3xx 直接报错，不跟随到同源或跨源地址），因此必须配置最终 endpoint。

本地开发可显式设置：

```sh
ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true
```

该例外只允许 `http://localhost`、`http://127.0.0.0/8` 和 `http://[::1]`，不能用于其他主机，也不允许跳过 TLS 验证。env 为空视为 `false`，非法布尔值会让 `Provision` 失败（fail closed），不会静默关闭限制。

`ACME_HUB_PROXY` 为调用 acme-hub 的请求指定专用代理，支持 `http://`、`https://`、`socks5://`；非法值会让 `Provision` 直接失败。它与 `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true` 互斥（防止本地 HTTP 经代理离开本机），同时设置会让 `Provision` 报错。未设置时沿用 Go 默认 transport 行为（包括进程级 `HTTPS_PROXY` / `NO_PROXY`）；设置后 SDK 使用独立的 client/transport，只影响 acme-hub 请求，不改动全局 transport。

单次签发请求超时为 120 秒（冷签发包含 DNS-01 传播和 CA 验证）。

## acme-hub 侧配置

在 acme-hub 的 `clients` 表创建一个 client，`token` 填 Caddy 侧使用的值，`allow` 填对应域名规则（`fulltext` 或 `suffix`）。

## 缓存与续签

**设计原则**：SDK 负责解析 acme-hub 的 `Cache-Control` 并暴露 `MaxAge`，插件只按该值做 TTL 缓存，不做自适应决策。续签完全由 acme-hub 管理。

### 为什么推荐 `renewal_window_ratio 0.01`

Caddy 默认的 `renewal_window_ratio` 是 `0.3333`（证书剩余 33% 寿命时触发续期）。但这会与 acme-hub 的续签逻辑冲突：

- acme-hub 通过 `Cache-Control: max-age=N` 控制插件缓存时间
- Caddy 的 certmagic 在证书剩余 33% 时驱逐缓存，强制调插件重新拉取
- 如果 acme-hub 的 `Cache-Control` 设置的缓存时间比 certmagic 驱逐时间长，certmagic 会提前驱逐，导致不必要的 API 调用

设置 `renewal_window_ratio 0.01` 后：
- certmagic 仅在证书剩余 1% 寿命时才驱逐（90 天证书 → 剩余不到 1 天）
- acme-hub 通过 `Cache-Control` 完全控制缓存时间
- 插件只在缓存过期时调 API，certmagic 基本不干预

### 缓存流程

```
1. 插件请求证书 → acme-hub 返回证书 + Cache-Control: max-age=N
2. 插件缓存 N 秒
3. 缓存过期 → 下次 TLS 握手调 API
4. acme-hub 决定返回缓存证书或续签后的新证书
5. 重复
```

`max-age=0` 或无 `Cache-Control` 时不缓存，每次都调 API。

## 模块 ID

`tls.get_certificate.acmehub`
