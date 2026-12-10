<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { v7 as uuidv7 } from "uuid";
import {
  buildPubKeyProofMessage,
  getPubKeyPasskeyKeys,
  PasskeyRequestError,
  PubKeyPasskeyRequestError,
  refreshPubKeyPasskeyKeys,
  registerPasskey,
  registerPubKeyPasskey,
  supportsPasskeys,
  type PasskeyRegistrationResult,
  type PubKeyPasskeyKeysResult,
} from "@geektr.cloud/acrux-auth";
import type { ResolvedPubKey } from "@geektr.cloud/acrux-auth/pubkey-types";
import {
  PubKeyClient,
  type PubKeyClientSubmitPayload,
} from "@/components/acrux-ui/auth";
import { Text } from "@/components/acrux-ui/base";
import { Notice } from "@/components/acrux-ui/display";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

const props = withDefaults(
  defineProps<{
    reconciling?: boolean;
    variant?: "page" | "inline";
    showName?: boolean;
    title?: string;
    description?: string;
  }>(),
  {
    reconciling: false,
    variant: "page",
    showName: false,
    title: "首次设置 Passkey",
    description:
      "为固定管理员 root 创建 Passkey，并使用受信任的 PGP 私钥签名授权。私钥不会离开本机，注册完成后也不会自动登录。",
  },
);
const emit = defineEmits<{
  enrolled: [payload: { id: string; name: string }];
  reconcile: [];
  cancel: [];
  "session-check": [complete: (authenticated: boolean) => void];
}>();
const isPage = computed(() => props.variant === "page");
const sessionChecking = ref(false);
const nameId = `passkey-enrollment-name-${useId()}`;
const nameDescriptionId = `${nameId}-description`;

const USERNAME = "root";
const sessionExpiredText = "登录状态已失效，正在跳转登录页…";
const unsupportedText =
  "当前浏览器或访问环境不支持 Passkey，请使用支持 WebAuthn 的浏览器，并确保通过 HTTPS 或 localhost 访问。";

type KeysState = "loading" | "ready" | "error" | "disabled";

const keys = ref<ResolvedPubKey[]>([]);
const keysState = ref<KeysState>("loading");
const keysMessage = ref("");
const refreshing = ref(false);
const fingerprint = ref("");

const passkeySupported = ref<boolean | null>(null);
const creating = ref(false);
const createError = ref<string | null>(null);
const credential = ref<PasskeyRegistrationResult | null>(null);
const passkeyName = ref("");
const message = ref("");

const submitting = ref(false);
const submitError = ref<string | null>(null);
const enrolled = ref(false);

const contentSummary = computed(() => {
  const passkey = creating.value
    ? "创建中"
    : credential.value
      ? "已创建"
      : "未创建";
  return `管理员：${USERNAME} · Passkey：${passkey}`;
});

const applyKeys = (result: PubKeyPasskeyKeysResult) => {
  if (result.keys.length > 0) {
    keys.value = result.keys;
    keysState.value = "ready";
    keysMessage.value = "";
    return;
  }

  keys.value = [];
  if (result.status === "loading") {
    keysState.value = "loading";
    keysMessage.value = "正在加载公钥，请稍候。";
    return;
  }
  keysState.value = "error";
  keysMessage.value =
    result.status === "error"
      ? "公钥暂不可用，请刷新后重试。"
      : "未找到可用于授权的公钥，请联系管理员检查配置。";
};

const failKeys = (errorMessage: string) => {
  if (keys.value.length > 0) {
    keysState.value = "ready";
    keysMessage.value = `${errorMessage} 可继续使用当前已加载的公钥。`;
    return;
  }
  keysState.value = "error";
  keysMessage.value = errorMessage;
};

const keysErrorText = (caught: unknown): string => {
  if (caught instanceof PubKeyPasskeyRequestError) {
    if (caught.status === 401 || caught.status === 403) {
      return "公钥请求被服务器拒绝，请刷新页面后重试。";
    }
    if (caught.status === 503) {
      return "公钥服务尚未就绪，请稍后重试。";
    }
    return "公钥加载失败，请稍后重试。";
  }
  return "网络错误，无法连接公钥服务。";
};

// 匿名 bootstrap 的预期 401 不做 session 核对；inline 由父页恢复真实会话状态。
const checkInlineSession = async (caught: unknown): Promise<boolean | null> => {
  const unauthorized =
    (caught instanceof PubKeyPasskeyRequestError ||
      caught instanceof PasskeyRequestError) &&
    caught.status === 401;
  if (isPage.value || !unauthorized) return null;

  sessionChecking.value = true;
  try {
    return await new Promise<boolean>((resolve) => {
      emit("session-check", resolve);
    });
  } finally {
    sessionChecking.value = false;
  }
};

const failKeysFromRequest = async (caught: unknown) => {
  const authenticated = await checkInlineSession(caught);
  if (authenticated === false) {
    keys.value = [];
    keysState.value = "error";
    keysMessage.value = sessionExpiredText;
    return;
  }
  failKeys(keysErrorText(caught));
};

const loadKeys = async () => {
  if (refreshing.value || sessionChecking.value) return;
  refreshing.value = true;
  try {
    applyKeys(await getPubKeyPasskeyKeys());
  } catch (caught) {
    if (caught instanceof PubKeyPasskeyRequestError && caught.status === 404) {
      keys.value = [];
      keysState.value = "disabled";
      keysMessage.value = "PGP 授权注册当前不可用，请联系管理员检查配置。";
    } else {
      await failKeysFromRequest(caught);
    }
  } finally {
    refreshing.value = false;
  }
};

const refreshKeys = async () => {
  if (refreshing.value || sessionChecking.value) return;
  refreshing.value = true;
  try {
    applyKeys(await refreshPubKeyPasskeyKeys());
  } catch (caught) {
    if (caught instanceof PubKeyPasskeyRequestError && caught.status === 404) {
      keys.value = [];
      keysState.value = "disabled";
      keysMessage.value = "PGP 授权注册当前不可用，请联系管理员检查配置。";
    } else {
      await failKeysFromRequest(caught);
    }
  } finally {
    refreshing.value = false;
  }
};

const createErrorText = (caught: unknown): string => {
  if (caught instanceof DOMException) {
    if (caught.name === "NotAllowedError" || caught.name === "AbortError") {
      return "Passkey 创建已取消或未完成，请重试。";
    }
    if (caught.name === "SecurityError") {
      return "当前环境无法安全创建 Passkey，请通过 HTTPS 或 localhost 访问。";
    }
    if (caught.name === "InvalidStateError") {
      return "认证器报告凭据状态冲突，请更换认证器或重试。";
    }
    if (caught.name === "NotSupportedError") {
      return "当前浏览器或认证器不支持此 Passkey 操作。";
    }
  }
  if (caught instanceof PasskeyRequestError) {
    if (caught.status === 401) {
      return isPage.value
        ? "匿名注册未启用或挑战已过期，请刷新页面后重试。"
        : "登录状态已失效或注册挑战已过期，请刷新页面后重试。";
    }
    if (caught.status === 403) {
      return "注册请求被服务器拒绝，请刷新页面后重试。";
    }
    if (caught.status === 404) {
      return isPage.value
        ? "匿名注册入口已关闭，可能已有其他凭据完成登记；请核对配置，不要重新创建。"
        : "注册入口不可用，请核对凭据列表后重试。";
    }
    if (caught.status === 409) {
      return "已有其他凭据完成登记或配置发生冲突；请核对配置，不要重新创建。";
    }
    if (caught.status === 410) {
      return "注册挑战已过期，请重试。";
    }
    if (caught.status === 413) {
      return "注册内容过大，请更换认证器后重试。";
    }
    if (caught.status === 415) {
      return "注册请求格式不被支持，请刷新页面后重试。";
    }
    if (caught.status === 500) {
      return "服务器未能确认创建结果，请等待配置核对完成。";
    }
    if (caught.status === 503) {
      return "注册服务暂不可用，请稍后重试。";
    }
  }
  if (caught instanceof TypeError) {
    return "网络错误，Passkey 创建结果未确认；请等待配置核对完成。";
  }
  return "Passkey 创建失败，请稍后重试。";
};

const shouldReconcileCreate = (caught: unknown): boolean => {
  if (caught instanceof PasskeyRequestError) {
    return [401, 404, 409, 500].includes(caught.status);
  }
  return caught instanceof TypeError;
};

const createPasskey = async () => {
  if (
    creating.value ||
    submitting.value ||
    enrolled.value ||
    props.reconciling ||
    sessionChecking.value
  )
    return;
  creating.value = true;
  createError.value = null;
  submitError.value = null;
  try {
    // 点击时重新检测；registerPasskey 也只在此用户手势中调用。
    passkeySupported.value = await supportsPasskeys();
    if (!passkeySupported.value) {
      createError.value = unsupportedText;
      return;
    }

    // attestation 只生成待授权凭据，不写 session，也不代表注册完成。
    const registered = await registerPasskey();
    credential.value = registered;
    message.value = buildPubKeyProofMessage(uuidv7(), USERNAME, registered);
  } catch (caught) {
    const authenticated = await checkInlineSession(caught);
    createError.value =
      authenticated === false ? sessionExpiredText : createErrorText(caught);
    if (authenticated !== false && shouldReconcileCreate(caught)) {
      emit("reconcile");
    }
  } finally {
    creating.value = false;
  }
};

const submitErrorText = (status: number): string => {
  if (status === 401) {
    return "PGP 签名验证失败，请确认所选公钥、待签名内容与 armored 签名一致。";
  }
  if (status === 403) {
    return "注册请求被服务器拒绝，请刷新页面后重试。";
  }
  if (status === 404) {
    return "注册入口已关闭，可能已有其他凭据完成登记；本次结果未确认，请核对配置。";
  }
  if (status === 409) {
    return "已有其他凭据完成登记或配置发生冲突；本次结果未确认，请核对配置，不要重新创建。";
  }
  if (status === 410) {
    return "签名消息已过期，请重新创建 Passkey 生成新消息。";
  }
  if (status === 413) {
    return "签名内容过大，请检查粘贴内容后重试。";
  }
  if (status === 415) {
    return "注册请求格式不被支持，请刷新页面后重试。";
  }
  if (status === 500) {
    return "服务器未能确认注册结果；当前 Passkey 与签名消息会保留，请等待配置核对完成。";
  }
  if (status === 503) {
    return "注册服务或存储暂不可用，请稍后重试；当前 Passkey 与签名消息会保留。";
  }
  if (status === 400) {
    return "请求内容或签名格式无效，请检查后重试。";
  }
  return "授权注册失败，请稍后重试。";
};

const shouldReconcileSubmit = (caught: unknown): boolean => {
  if (caught instanceof PubKeyPasskeyRequestError) {
    return (
      [404, 409, 500].includes(caught.status) ||
      (caught.status >= 200 && caught.status < 300)
    );
  }
  // fetch 网络失败及响应处理异常都无法证明服务端没有写入。
  return true;
};

const onSubmit = async (payload: PubKeyClientSubmitPayload) => {
  if (
    submitting.value ||
    creating.value ||
    enrolled.value ||
    props.reconciling ||
    sessionChecking.value
  )
    return;
  if (!credential.value || message.value.length === 0) {
    submitError.value = "请先创建 Passkey，生成待签名消息。";
    return;
  }

  const current = credential.value;
  submitting.value = true;
  submitError.value = null;
  try {
    const request = {
      fingerprint: payload.fingerprint,
      message: message.value,
      signature: payload.signature,
      credential: { id: current.id, public_key: current.public_key },
      metadata: current.metadata,
    };
    const result = await registerPubKeyPasskey(request);
    // 只有服务端确认 registered 后才通知父页；credential/message 失败时均保留。
    enrolled.value = true;
    emit("enrolled", {
      id: result.id,
      name: props.showName ? passkeyName.value.trim() : "",
    });
  } catch (caught) {
    const authenticated = await checkInlineSession(caught);
    submitError.value =
      authenticated === false
        ? sessionExpiredText
        : caught instanceof PubKeyPasskeyRequestError
          ? submitErrorText(caught.status)
          : "网络错误，授权注册结果未确认；当前 Passkey 与签名消息会保留，请等待配置核对完成。";
    if (authenticated !== false && shouldReconcileSubmit(caught)) {
      emit("reconcile");
    }
  } finally {
    submitting.value = false;
  }
};

onMounted(() => {
  void supportsPasskeys().then(
    (supported) => {
      passkeySupported.value = supported;
    },
    () => {
      passkeySupported.value = false;
    },
  );
  void loadKeys();
});
</script>

<template>
  <PubKeyClient
    v-if="keysState === 'ready'"
    v-model:fingerprint="fingerprint"
    :variant="isPage ? 'page' : 'modal'"
    :name="isPage ? 'acme-hub-enrollment' : 'acme-hub-passkey-add'"
    :message="message"
    :content-summary="contentSummary"
    :public-keys="keys"
    :loading="submitting"
    :disabled="
      creating || refreshing || enrolled || props.reconciling || sessionChecking
    "
    submit-label="提交 PGP 授权"
    loading-label="正在验证并写入…"
    @submit="onSubmit"
  >
    <template #guide>
      <div class="flex flex-wrap items-start justify-between gap-4">
        <header class="grid max-w-2xl gap-2">
          <Text :variant="isPage ? 'h1' : 'h3'">{{ props.title }}</Text>
          <Text variant="lead">{{ props.description }}</Text>
        </header>
        <div class="flex flex-wrap gap-2">
          <Button
            v-if="!isPage"
            type="button"
            variant="secondary"
            :disabled="
              creating ||
              submitting ||
              enrolled ||
              props.reconciling ||
              sessionChecking
            "
            @click="emit('cancel')"
          >
            取消
          </Button>
          <Button
            type="button"
            variant="secondary"
            :disabled="
              refreshing ||
              creating ||
              submitting ||
              enrolled ||
              props.reconciling ||
              sessionChecking
            "
            @click="refreshKeys"
          >
            {{ refreshing ? "刷新中…" : "刷新公钥" }}
          </Button>
        </div>
      </div>
    </template>

    <template #default>
      <section
        class="grid min-w-0 content-start gap-3"
        aria-labelledby="create-passkey-title"
      >
        <div class="grid gap-1">
          <h2 id="create-passkey-title" class="text-xs font-medium">
            创建管理员 Passkey
          </h2>
          <Text variant="muted">
            {{
              isPage
                ? "点击后由浏览器创建凭据；匿名 attestation 不会写入登录会话。"
                : "点击后由浏览器创建凭据；此步骤仅生成待授权凭据，不会改变当前登录会话。"
            }}
          </Text>
        </div>
        <div v-if="props.showName" class="grid gap-1.5">
          <label :for="nameId" class="text-xs font-medium">
            Passkey 名称（可选）
          </label>
          <p :id="nameDescriptionId" class="text-xs text-muted-foreground">
            用于区分不同认证器，最多 100 个字符；登记后也可在列表中修改。
          </p>
          <Input
            :id="nameId"
            v-model="passkeyName"
            name="passkey_name"
            maxlength="100"
            :disabled="
              creating ||
              submitting ||
              refreshing ||
              enrolled ||
              props.reconciling ||
              sessionChecking ||
              passkeySupported === false
            "
            :aria-describedby="nameDescriptionId"
          />
        </div>
        <div>
          <Button
            type="button"
            class="w-full sm:w-auto"
            :disabled="
              creating ||
              submitting ||
              refreshing ||
              enrolled ||
              props.reconciling ||
              sessionChecking ||
              passkeySupported === false
            "
            @click="createPasskey"
          >
            {{
              creating
                ? "等待 Passkey 对话框…"
                : credential
                  ? "重新创建 Passkey"
                  : "创建 Passkey"
            }}
          </Button>
        </div>
        <Text v-if="credential" variant="muted">
          待签名消息已生成。提交失败时可保留当前凭据与消息直接重试。
        </Text>
        <Notice
          v-if="passkeySupported === false"
          tone="warning"
          title="无法创建 Passkey"
        >
          {{ unsupportedText }}
        </Notice>
        <Notice v-if="createError" tone="error" title="创建失败">
          {{ createError }}
        </Notice>
      </section>
    </template>

    <template #page-aside>
      <div class="grid gap-3">
        <Notice
          v-if="props.reconciling"
          tone="info"
          title="正在核对 Passkey 配置"
        >
          {{
            isPage
              ? "注册结果尚未确认，正在查询服务器状态；不会自动登录。"
              : "注册结果尚未确认，正在刷新凭据列表；不会改变当前会话。"
          }}
        </Notice>
        <Notice v-if="keysMessage" tone="error" title="公钥刷新失败">
          {{ keysMessage }}
        </Notice>
        <Notice v-if="submitError" tone="error" title="授权注册未完成">
          {{ submitError }}
        </Notice>
        <Notice v-if="enrolled" tone="success" title="PGP 授权已验证">
          {{
            isPage
              ? "正在确认 Passkey 配置状态。随后请使用 Passkey 显式登录。"
              : "Passkey 已添加，正在刷新凭据列表。"
          }}
        </Notice>
      </div>
    </template>
  </PubKeyClient>

  <div
    v-else
    :class="
      isPage
        ? 'min-h-svh w-full bg-background text-foreground'
        : 'w-full min-w-0 bg-background text-foreground'
    "
  >
    <component
      :is="isPage ? 'main' : 'section'"
      :class="
        isPage
          ? 'mx-auto flex min-h-svh w-full max-w-xl items-center px-4 py-8'
          : 'w-full min-w-0'
      "
    >
      <Card class="w-full">
        <CardHeader>
          <CardTitle class="text-lg">{{ props.title }}</CardTitle>
          <CardDescription>
            {{
              isPage
                ? "使用 PGP 私钥为固定管理员 root 授权首个 Passkey。"
                : props.description
            }}
          </CardDescription>
        </CardHeader>
        <CardContent class="grid gap-4">
          <Notice
            v-if="keysState === 'disabled'"
            tone="warning"
            title="授权注册不可用"
          >
            {{ keysMessage }}
          </Notice>
          <Notice
            v-else-if="keysState === 'error'"
            tone="error"
            title="公钥加载失败"
          >
            {{ keysMessage }}
          </Notice>
          <Notice v-else tone="info" title="正在加载公钥">
            {{ keysMessage || "正在加载公钥…" }}
          </Notice>
          <div class="flex flex-col gap-2 sm:flex-row">
            <Button
              v-if="!isPage"
              type="button"
              variant="secondary"
              class="w-full sm:w-auto"
              :disabled="refreshing || props.reconciling || sessionChecking"
              @click="emit('cancel')"
            >
              取消
            </Button>
            <Button
              type="button"
              variant="secondary"
              class="w-full sm:w-auto"
              :disabled="refreshing || sessionChecking"
              @click="loadKeys"
            >
              重新加载
            </Button>
            <Button
              type="button"
              class="w-full sm:w-auto"
              :disabled="refreshing || sessionChecking"
              @click="refreshKeys"
            >
              {{ refreshing ? "处理中…" : "刷新公钥" }}
            </Button>
          </div>
        </CardContent>
      </Card>
    </component>
  </div>
</template>
