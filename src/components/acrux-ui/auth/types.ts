import type { ResolvedPubKey } from "@geektr.cloud/acrux-auth/pubkey-types";

/** 前端 provider 入口。只包含安全公开字段，绝不放 client secret。 */
export interface AuthLoginProvider {
  id: string;
  label: string;
  href: string;
}

export interface AuthLoginSubmitPayload {
  username: string;
  password: string;
}

export interface AuthLoginProps {
  /** v-model:username；未绑定时默认空字符串，由 app 显式给出初始用户。 */
  username?: string;
  /** v-model:password。 */
  password?: string;
  loading?: boolean;
  disabled?: boolean;
  error?: string | null;
  title?: string;
  description?: string;
  usernameLabel?: string;
  passwordLabel?: string;
  submitLabel?: string;
  loadingLabel?: string;
  providersLabel?: string;
  separatorLabel?: string;
  /** 表单 name / id 前缀，默认 `auth`。 */
  name?: string;
  providers?: AuthLoginProvider[];
}

export interface AuthLoginFieldSlotProps {
  id: string;
  fieldName: string;
  value: string;
  setValue: (value: string) => void;
  disabled: boolean;
  invalid: boolean;
}

export interface AuthLoginActionSlotProps {
  loading: boolean;
  disabled: boolean;
}

export interface AuthLoginErrorSlotProps {
  message: string;
}

export interface AuthLoginProviderSlotProps {
  provider: AuthLoginProvider;
  index: number;
}

/**
 * AuthLogin 的插槽约定。除 `header` / `providers` 等整体插槽外，
 * `username` / `password` / `userpass-actions` 都有可用 fallback，不是全替换黑盒。
 */
export interface AuthLoginSlots {
  before?: () => unknown;
  header?: () => unknown;
  title?: () => unknown;
  description?: () => unknown;
  error?: (props: AuthLoginErrorSlotProps) => unknown;
  username?: (props: AuthLoginFieldSlotProps) => unknown;
  password?: (props: AuthLoginFieldSlotProps) => unknown;
  userpass?: (props: AuthLoginActionSlotProps) => unknown;
  "userpass-actions"?: (props: AuthLoginActionSlotProps) => unknown;
  separator?: () => unknown;
  providers?: () => unknown;
  provider?: (props: AuthLoginProviderSlotProps) => unknown;
  footer?: () => unknown;
  after?: () => unknown;
  "before-form"?: () => unknown;
  "after-form"?: () => unknown;
}

export interface AuthLoginEmits {
  submit: [payload: AuthLoginSubmitPayload];
}

/** `PubKeyClient` 的布局形态：独立页面或大模态。 */
export type PubKeyClientVariant = "page" | "modal";

export interface PubKeyClientProps {
  /** 被签名原文；只用于生成命令和展示，不会被执行或求值。 */
  message: string;
  /** 已解析的公钥，调用方保证 fingerprint 完整且唯一。 */
  publicKeys: ResolvedPubKey[];
  /** v-model:fingerprint；空值时自动落到第一个公钥。 */
  fingerprint?: string;
  /** 准备阶段折叠时追加的调用方摘要，例如用户名与 Passkey 状态。 */
  contentSummary?: string;
  loading?: boolean;
  disabled?: boolean;
  /** 表单 name / id 前缀，默认 `pubkey`。 */
  name?: string;
  submitLabel?: string;
  loadingLabel?: string;
  /**
   * 布局形态：`page` 用于独立 URL 的整页拦截，`modal` 用于大模态内的签名动作。
   * 默认 `modal`。两种形态共享同一套插槽与提交行为，仅外层布局和滚动方式不同。
   */
  variant?: PubKeyClientVariant;
  /** 使用粗俗的 shell tab 文案（`Normal Shell` / `Fucking PowerShell`），默认 `false`。 */
  vulgar?: boolean;
}

/** UI 提交契约；transport 请求体仍由 acrux-auth 的共享 DTO 定义。 */
export interface PubKeyClientSubmitPayload {
  fingerprint: string;
  signature: string;
}

export interface PubKeyClientCommandSlotProps {
  /** 无内容或无公钥时为 `null`，不会产出残缺命令。 */
  command: string | null;
}

export interface PubKeyClientKeySlotProps {
  publicKey: ResolvedPubKey;
  fingerprint: string;
}

export interface PubKeyClientDefaultSlotProps {
  publicKey: ResolvedPubKey | null;
  fingerprint: string;
  command: string | null;
  disabled: boolean;
  loading: boolean;
}

export interface PubKeyClientActionSlotProps {
  disabled: boolean;
  loading: boolean;
}

export interface PubKeyClientErrorSlotProps {
  message: string;
}

export interface PubKeyClientSlots {
  /** 签名流程说明；page 可用作全宽页面标题。 */
  guide?: (props: PubKeyClientCommandSlotProps) => unknown;
  /** 两种 variant 都在三阶段表单之后追加全宽内容；名称为兼容保留。 */
  "page-aside"?: () => unknown;
  /** 所选公钥的详情；默认展示 fingerprint 与折叠的 armored key。 */
  key?: (props: PubKeyClientKeySlotProps) => unknown;
  /**
   * 准备阶段的公钥选择之后追加的自定义表单字段，例如 username / Passkey。
   * 与其它准备字段位于同一无内部分卡区域。
   */
  default?: (props: PubKeyClientDefaultSlotProps) => unknown;
  /** 命令展示；默认 `CodeBlock` 只读纯文本，不执行。 */
  command?: (props: PubKeyClientCommandSlotProps) => unknown;
  /**
   * 提交按钮内部内容，fallback 为 `submitLabel` / `loadingLabel`。
   * 原生 submit button 始终保留，不会因为覆盖本插槽而丢失提交语义。
   */
  button?: (props: PubKeyClientActionSlotProps) => unknown;
  /** 整个动作区（包住原生 submit button）；需要完全替换按钮时才用。 */
  actions?: (props: PubKeyClientActionSlotProps) => unknown;
  /** 校验错误；默认纯文本 `role="alert"`。 */
  error?: (props: PubKeyClientErrorSlotProps) => unknown;
}

export interface PubKeyClientEmits {
  "update:fingerprint": [fingerprint: string];
  /** 选择变化（含初始）时给出完整公钥，方便调用方同步 username 候选。 */
  select: [publicKey: ResolvedPubKey | null];
  submit: [payload: PubKeyClientSubmitPayload];
}
