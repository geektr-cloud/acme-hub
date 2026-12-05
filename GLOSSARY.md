# acme-hub

ACME 证书管理中枢的领域语言。本文只固定项目术语及其边界，不记录实现方案。

## Language

**ACMEHub DSN**:
把 Consumer ID、Consumer token 与 acme-hub 服务地址合并为一个变量承载的完整凭据配置；它不包含证书域名、输出位置或部署策略，泄露后与 token 泄露等价。
_Avoid_: 证书域名、endpoint URL、普通服务链接、非敏感配置

**Consumer Source CIDR Allowlist**:
允许某个消费者从哪些客户端网段请求 PKI 证书服务的来源地址集合；空集合表示不按来源地址限制。它是消费者身份与域名权限之外的独立边界。
_Avoid_: 域名 allow、endpoint allowlist、deny rules

**ACME Account Name**:
ACME 账户在 acme-hub 中的人读显示名称，不是联系人 email、CA 账户资源 URL、管理员名称或 Passkey 名称。
_Avoid_: 账户用户名、签发邮箱、accountUrl、root

**Certificate Material**:
交给消费者使用的完整证书、证书链及私钥；不包含证书有效期、缓存元数据或 **Certificate Material Fetch Time** 等关联事实。
_Avoid_: 证书响应、证书缓存、获取时间

**Certificate Material Fetch Time**:
任一消费者最近一次通过对外 PKI 服务成功取得完整证书及私钥材料的时间；它是整张证书共享的获取时间，不证明客户端已落盘或部署，也不等同于证书签发、续期或修改时间。
_Avoid_: 上次列表时间、上次签发时间、updatedAt、单消费者获取时间

**Idle Certificate Cleanup**:
证书超过闲置期限后，从 acme-hub 删除本地证书记录及私钥的生命周期处理；它不吊销 CA 证书，也不删除客户端文件、Caddy 缓存或 Kubernetes Secret。
_Avoid_: 证书吊销、日志清理、DNS challenge 清理、managed TLS Secret 回收
