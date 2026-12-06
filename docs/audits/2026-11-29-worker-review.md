# Worker 只读审查记录（2026-11-29）

对 `server/` 的一次只读审查发现以下业务 / 安全问题。**本轮只做文档与鉴权升级，
以下全部未修复、未验证修复**；后续单独排期处理。

## P1

### 1. 含私钥的响应允许共享缓存

`/pki/v1/certificates/lookup` 与 `/pki/v1/certificates/issue` 的 JSON 响应含
`privateKey`，但 `server/core/pki/routes.ts` 只设置
`Cache-Control: cacheControl(...)`（`max-age=<秒>` 或 `max-age=0,
must-revalidate`），没有 `private` 或 `no-store`。共享缓存、CDN 或中间代理可能
缓存并回放私钥材料。

处理方向：任何含私钥的响应至少 `Cache-Control: private, no-store`；证书元数据
列表可继续有限缓存。当前行为未改。

### 2. `ResourceLock` 获取不是原子操作

`server/core/resource-locks/service.ts` 的 `acquire()` 先清过期行，再
`SELECT` 现有行判断 owner，最后逐条 `INSERT ... ON CONFLICT DO UPDATE`。两个并
发请求可以同时通过冲突检查、都认为自己拿到锁；多域名锁也是逐条写入，失败时没
有回滚，可能留下部分锁。锁 TTL 为 `ISSUE_TTL_MS = 120_000`，但 DNS-01 签发可
能超过该时长；`renew()` 已实现却未在签发路径调用。`release(owner)` 会删除该
owner 的全部锁，粒度偏大。

后果包括并发签发、重复 ACME 订单与速率限制消耗。处理方向：原子条件写入 / 事务
化批量获取、失败回滚、长任务心跳续期、按 run 精确释放。当前行为未改。

## P2

### 3. SSE 失败事件把内部错误文本写给公开流

`server/core/pki/routes.ts` 的 SSE 分支在 catch 中把 `err.message` 直接放进
`{ type: "failed", status, message }` 发给消费者；任意内部错误（数据库、DNS
provider、ACME 账户细节）都可能出现在公开流里。同一路径没有把客户端断开
（AbortSignal）传给签发流程，`Accept` 也只用子串匹配 `text/event-stream`。

处理方向：对外只发稳定英文错误码，内部细节只进日志；传播取消信号；收紧 Accept
判断。当前行为未改。

### 4. 错误模型只识别自定义 `HttpError`

`@geektr.cloud/acrux-server` 的 `ErrorHandler` 只把 `HttpErr()` 产生的 `HttpError` 序列化为
对应状态码；任何其他异常——包括 Hono 的 `HTTPException`——都统一变成 500
`Internal server error`。SSE 分支又单独用 `.status` 猜测状态码，两套逻辑容易
漂移。处理方向：统一识别 `HTTPException` 与自定义错误，复用同一状态码 / 响应头
映射。当前行为未改。

## P3

### 5. 登录端点无内置限流

userpass 与 Access 登录都依赖边缘 WAF / rate limit；Worker 内没有尝试次数限制。
单管理员场景风险较低，但公网暴露时仍应配置边缘规则。当前未加。

### 6. `/pki/v1/certificates/lookup` 的 `domain` 参数无数量上限

`c.req.queries("domain")` 接受任意多个值，随后逐域解析与匹配证书；可被用来放
大数据库与证书解析开销。当前未加 `clamp`。

## 备注

- `GET /api/settings` 回显 `admin_password` 是已知并接受的单管理员取舍，见
  `AGENTS.md`；本轮不改变。
- 本次鉴权升级只更换 session 与登录路径，不涉及上述 PKI / 锁 / SSE 行为。
