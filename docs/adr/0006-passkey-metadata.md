# Passkey 登记元数据与展示名称

**Status**: accepted

**Amends**: [ADR 0005](./0005-multi-passkey-management.md)

## 背景

ADR 0005 建立了以 D1 为权威来源的多 Passkey 集合，但凭据列表还缺少可编辑的人读名称与登记时的设备线索。PGP source 的首次解析也需要明确的等待与失败语义，不能用中间 `loading` 响应让前端无限等待。本决策只补充这些管理展示能力和相应的数据边界；ADR 0005 的认证、PGP 授权、session、删除与恢复规则继续有效，不被全量替代。

## 决定

### PGP keys 等待与重试

- `GET /api/auth/pubkey/keys` 等待当前 per-isolate singleflight Promise；同一 isolate 的并发请求共享该次解析，完成后返回真实结果或错误。
- 失败结束本次 singleflight，后续 GET 可以重新发起解析。不得缓存 rejected Promise，也不返回需要前端自行轮询却可能永久不变的中间 `loading`。
- 等待会延长首次或并发请求的响应时间，但能把上游失败显式交给调用方重试，避免 UI 卡在非终态。

### 认证 value 与 sidecar

- legacy `passkey_credential` 与每个 `passkey_credential:<id>` 的认证 value 始终保持 `{id,public_key}`，不加入名称或元数据。
- 每把凭据的登记元数据与名称另存内部 Setting `passkey_credential_meta:<id>`。sidecar 不进公开 `KEYS`，不经通用 settings API 修改或回显，也不写日志。
- 登录只解析认证 value；sidecar 缺失或损坏只让管理展示降级，不触发认证集合的 fail closed，也不影响 Passkey 登录。
- legacy 凭据没有登记快照，其 Registration Metadata 字段显示 unknown，不从 public key 或后续断言反推、伪造。

### 登记快照与 Display Name

- Passkey Registration Metadata 只含 `aaguid`、`fmt`、`counter`、`transports`、`backup_eligible`（BE）、`backed_up`（BS）与 `device_type`，在登记时快照；后续认证不回写这份登记快照。
- `name` 是 sidecar 中独立的可空 Display Name，不属于 Registration Metadata。首个无凭据 bootstrap 不展示名称输入；登记后可通过受管理 session 保护的 `PATCH /api/settings/passkeys/:id` 重命名或清空。
- `GET /api/settings/passkeys` 负责组合认证凭据、登记快照、Display Name 与派生展示信息。PATCH 只修改 Display Name；DELETE 与最后一把删除规则沿用 ADR 0005，均不改变认证集合的权威来源。

### 第二跳展示信息与信任边界

- 登记元数据只用于展示，不纳入 PGP 签名，也不作为安全策略、登录门禁或授权判断的输入。PGP 授权只证明本次登记获准，不为元数据字段背书。
- `fmt` 为 `none`（attestation none）时，AAGUID、BE、BS 与 counter 都不能作为厂商可信证明。第二跳按 AAGUID 查询到厂商资料，也只是 UX 富化，不能把自声明的登记字段升级为经过验证的设备身份或认证能力。
- 不保存 raw attestation、`clientDataJSON`、extensions、IP 或 UA。展示需要的完整字段仅限上述登记快照，不以排障或富化为由扩大留存范围。

### C-MDS 获取与降级

- 厂商、型号与 icon 由服务端根据登记快照中的 AAGUID，按需查询 FIDO Convenience Metadata Service（C-MDS）并做 per-isolate 缓存。浏览器不直接请求 C-MDS 或其他第三方。
- 单次获取 5 秒超时或失败即使用展示 fallback，不阻塞凭据列表。只持久化 AAGUID，不持久化 C-MDS 返回的厂商、型号或 icon；映射缺失、legacy 无快照或上游失败时显示 unknown 与通用图标。
- per-isolate 缓存只优化展示，不是凭据集合或厂商身份的权威来源，也不改变 ADR 0005 的跨 isolate 认证语义。

### 设置页呈现

- 设置页使用“通用”与“Passkey”页内 tabs，默认打开“通用”。隐藏 panel 保持挂载，切换 tab 不卸载内容或重置其本地状态。
- Passkey 专用展示组件默认呈现 Display Name、厂商、型号等易读信息；Eye 按钮展开上述完整登记字段。默认视图与展开视图使用同一份数据，不另建一套可信语义。

## 兼容、许可与代价

- sidecar 与认证 value 分离使旧版本可以忽略新增记录：回滚到不识别 `passkey_credential_meta:<id>` 的版本后，仍能按原 `{id,public_key}` 登录，只是没有新增名称和元数据展示能力。无需为回滚改写认证记录。
- C-MDS 的友好名称与厂商图标按服务条款及各自权利声明使用。仓库不提交完整 C-MDS 快照或其中图标，避免形成需要单独核对许可、署名与更新义务的再分发副本，也避免快照陈旧；代价是缓存为空且上游不可用时只能回退 unknown，而没有仓库内离线副本。
- 名称与元数据改善多凭据可管理性，但不提供经过验证的设备清单。UI 必须把 unknown 与展示字段当作描述性信息，不能据此暗示认证器已认证或备份状态已经由 acme-hub 验证。
