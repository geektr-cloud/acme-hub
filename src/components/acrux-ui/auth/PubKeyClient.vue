<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch } from "vue";
import { CopyBtn, Text } from "../base";
import { CodeBlock, Disclosure, Notice } from "../display";
import { Select } from "../fields";
import { createStepperState, Stepper } from "../actions";
import type { StepperItem } from "../actions";
import { Button } from "../../ui/button";
import { Card } from "../../ui/card";
import { Textarea } from "../../ui/textarea";
import {
  createPowerShellSignCommand,
  createPubKeySignCommand,
  detectPreferredShell,
  formatPubKeyLongKeyId,
  normalizeFingerprint,
  type PubKeyShell,
} from "./pubkeyCommand";
import type {
  PubKeyClientEmits,
  PubKeyClientProps,
  PubKeyClientSlots,
  PubKeyClientSubmitPayload,
} from "./types";
import AuthError from "./AuthError.vue";

const props = withDefaults(defineProps<PubKeyClientProps>(), {
  fingerprint: "",
  contentSummary: "",
  loading: false,
  disabled: false,
  name: "pubkey",
  submitLabel: "验证签名",
  loadingLabel: "验证中…",
  variant: "modal",
  vulgar: false,
});

const emit = defineEmits<PubKeyClientEmits>();
defineSlots<PubKeyClientSlots>();

const fingerprint = defineModel<string>("fingerprint", { default: "" });
const signature = ref("");

const uid = useId();
const selectId = computed(() => `${props.name}-${uid}-key`);
const signatureId = computed(() => `${props.name}-${uid}-signature`);
const errorId = computed(() => `${props.name}-${uid}-error`);
const selectionErrorId = computed(() => `${props.name}-${uid}-key-error`);
const signatureHintId = computed(() => `${props.name}-${uid}-signature-hint`);
const messageWorkspaceLabelId = computed(
  () => `${props.name}-${uid}-message-workspace-label`,
);
const commandWorkspaceLabelId = computed(
  () => `${props.name}-${uid}-command-workspace-label`,
);

const tabId = (shell: PubKeyShell) => `${props.name}-${uid}-${shell}-tab`;

const isBusy = computed(() => props.loading || props.disabled);

/**
 * 匹配前去掉空白并转大写；空值回落到第一把公钥。
 * 非空但不匹配时保持 `null`，不回退，交给调用方纠正选择。
 */
const selectedKey = computed(() => {
  const wanted = normalizeFingerprint(fingerprint.value);
  if (!wanted) return props.publicKeys[0] ?? null;
  return (
    props.publicKeys.find(
      (key) => normalizeFingerprint(key.fingerprint) === wanted,
    ) ?? null
  );
});
const selectedFingerprint = computed(
  () => selectedKey.value?.fingerprint ?? "",
);

const shellOrder: PubKeyShell[] = ["unix", "powershell"];
// 先以 SSR 稳定的 unix 渲染，挂载后再按真实 userAgent 切到 Windows 的默认 tab。
const activeShell = ref<PubKeyShell>("unix");
const tabRefs = ref<HTMLButtonElement[]>([]);

const shellTabs = computed(() =>
  shellOrder.map((shell) => ({
    shell,
    label:
      shell === "unix"
        ? props.vulgar
          ? "Normal Shell"
          : "Unix-like Shell"
        : props.vulgar
          ? "Fucking PowerShell"
          : "PowerShell",
  })),
);

const setTabRef = (index: number, element: unknown) => {
  if (element instanceof HTMLButtonElement) tabRefs.value[index] = element;
};

const selectShell = (shell: PubKeyShell) => {
  activeShell.value = shell;
};

const onTabKeydown = (event: KeyboardEvent, index: number) => {
  let next = index;
  if (event.key === "ArrowRight") next = (index + 1) % shellOrder.length;
  else if (event.key === "ArrowLeft")
    next = (index - 1 + shellOrder.length) % shellOrder.length;
  else if (event.key === "Home") next = 0;
  else if (event.key === "End") next = shellOrder.length - 1;
  else return;

  event.preventDefault();
  const shell = shellOrder[next];
  if (!shell) return;
  // selection follows focus：方向键移动焦点时同步切换面板。
  selectShell(shell);
  void nextTick(() => tabRefs.value[next]?.focus());
};

const isPage = computed(() => props.variant === "page");
const rootClass = computed(() =>
  isPage.value
    ? "min-h-svh w-full min-w-0 bg-background text-foreground"
    : "w-full min-w-0",
);
const cardClass = computed(() =>
  isPage.value
    ? "mx-auto w-full min-w-0 max-w-5xl px-4 py-8 sm:px-8 sm:py-10"
    : "flex max-h-[85vh] w-full min-w-0 flex-col gap-0 py-0 shadow-sm",
);
const bodyClass = computed(() =>
  isPage.value
    ? "min-w-0"
    : "min-h-0 min-w-0 flex-1 overflow-y-auto p-4 sm:p-5",
);
const formClass = "mt-5 min-w-0";
const fieldLabelClass = "text-xs font-medium leading-none";
const workspaceLabelClass = "text-sm font-medium leading-none";
const messageMaxHeight = computed(() => (isPage.value ? "16rem" : "10rem"));
const commandMaxHeight = computed(() => (isPage.value ? "20rem" : "16rem"));
const actionsClass = "flex flex-wrap justify-start pt-1";

const command = computed(() => {
  if (!selectedKey.value || props.message.length === 0) return null;
  return activeShell.value === "powershell"
    ? createPowerShellSignCommand({
        message: props.message,
        fingerprint: selectedKey.value.fingerprint,
      })
    : createPubKeySignCommand({
        message: props.message,
        fingerprint: selectedKey.value.fingerprint,
      });
});

const flow = ref(
  createStepperState(props.message.length === 0 ? "prepare" : "sign"),
);

const longKeyId = computed(
  () => formatPubKeyLongKeyId(selectedFingerprint.value) || "未选择",
);
/** 详情区展示与复制用：完整规范化 primary fingerprint，不加分组空格。 */
const fullFingerprint = computed(() =>
  normalizeFingerprint(selectedFingerprint.value),
);
const preparationSummary = computed(() =>
  [`公钥 ${longKeyId.value}`, props.contentSummary.trim()]
    .filter(Boolean)
    .join(" · "),
);

const stepItems = computed<StepperItem[]>(() => [
  { id: "prepare", title: "准备签名", summary: preparationSummary.value },
  {
    id: "sign",
    title: "在本地签名",
    summary: !command.value
      ? "需要有效公钥和非空待签名内容"
      : flow.value.furthest === "submit"
        ? "待签名内容与命令已确认"
        : "待签名内容与命令已就绪",
    disabled: !command.value,
  },
  {
    id: "submit",
    title: "提交签名",
    summary: signature.value.trim()
      ? "签名已填写，可返回提交"
      : "粘贴本地生成的 armored 签名后提交",
    disabled: !command.value,
  },
]);

// 只在命中的情况下把模型收敛到公钥自身的 canonical fingerprint；未命中不动模型。
watch(
  selectedKey,
  (key) => {
    if (key && fingerprint.value !== key.fingerprint)
      fingerprint.value = key.fingerprint;
  },
  { immediate: true },
);

watch(selectedKey, (key) => emit("select", key));

const submitError = ref("");
const fingerprintSelection = computed<string | null>({
  get: () => selectedFingerprint.value,
  set: (value) => {
    fingerprint.value = value ?? "";
    submitError.value = "";
  },
});
const selectionError = computed(() => {
  if (selectedKey.value || props.publicKeys.length === 0) return "";
  return `所选公钥 ${formatPubKeyLongKeyId(fingerprint.value)} 不在可用列表中，请重新选择。`;
});
const showError = (message: string) => {
  submitError.value = message;
};

/** key / message 是签名输入的组成部分；变化后作废旧签名并重建可达阶段。 */
const resetFlowForInput = () => {
  signature.value = "";
  submitError.value = "";
  flow.value = createStepperState(
    props.message.length === 0 ? "prepare" : "sign",
  );
};

watch(
  () => props.message,
  (message, previous) => {
    if (message !== previous) resetFlowForInput();
  },
);
watch(selectedFingerprint, (value, previous) => {
  if (value !== previous) resetFlowForInput();
});

let submitLock = false;

const handleSubmit = () => {
  if (flow.value.current !== "submit" || submitLock || isBusy.value) return;
  if (!selectedKey.value) {
    showError(selectionError.value || "请选择用于验证签名的公钥");
    return;
  }
  if (!command.value) {
    showError("请填写要签名的内容");
    return;
  }
  if (signature.value.trim().length === 0) {
    showError("请粘贴 armored 签名");
    return;
  }

  submitLock = true;
  const payload: PubKeyClientSubmitPayload = {
    fingerprint: selectedKey.value.fingerprint,
    signature: signature.value,
  };
  emit("submit", payload);
  // 父组件通常立刻把 loading 设为 true；这个锁只挡住同一事件循环内的重复提交。
  setTimeout(() => {
    submitLock = false;
  }, 0);
};

onMounted(() => {
  activeShell.value = detectPreferredShell(
    typeof navigator === "undefined" ? undefined : navigator.userAgent,
  );
  emit("select", selectedKey.value);
});

watch(isBusy, (busy) => {
  if (!busy) submitError.value = "";
});
</script>

<template>
  <div data-slot="pubkey-client" :data-variant="variant" :class="rootClass">
    <component :is="isPage ? 'div' : Card" data-slot="card" :class="cardClass">
      <div data-slot="body" :class="bodyClass">
        <div :data-slot="isPage ? 'page-header' : 'guide'">
          <slot name="guide" :command="command">
            <Text variant="lead">
              准备签名信息，在本地终端执行命令生成 detached armor
              签名，再把签名粘贴回来提交。私钥不会离开本机。
            </Text>
          </slot>
        </div>

        <form
          data-slot="form"
          :class="formClass"
          :aria-busy="isBusy || undefined"
          @submit.prevent="handleSubmit"
        >
          <Stepper v-model="flow" :items="stepItems">
            <template #default="{ item, continue: continueStep }">
              <div
                v-if="item.id === 'prepare'"
                data-slot="step-content"
                class="grid min-w-0 grid-cols-[minmax(0,1fr)] content-start gap-5"
              >
                <div class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2">
                  <label :for="selectId" :class="fieldLabelClass">公钥</label>
                  <div v-if="publicKeys.length > 0" data-slot="key-select">
                    <Select
                      :id="selectId"
                      v-model="fingerprintSelection"
                      :items="publicKeys"
                      :transform-fn="
                        (key) => ({
                          value: key.fingerprint,
                          label: formatPubKeyLongKeyId(key.fingerprint),
                        })
                      "
                      placeholder="请选择公钥"
                      :disabled="isBusy || publicKeys.length === 1"
                      :aria-invalid="selectionError ? 'true' : undefined"
                      :aria-describedby="
                        selectionError ? selectionErrorId : undefined
                      "
                    />
                    <input
                      type="hidden"
                      :name="`${name}-fingerprint`"
                      :value="selectedFingerprint"
                      :disabled="isBusy"
                    />
                  </div>

                  <Notice v-else data-slot="key-empty"
                    >没有可用公钥，无法生成签名命令。</Notice
                  >
                  <Notice
                    v-if="selectionError"
                    :id="selectionErrorId"
                    data-slot="key-invalid"
                    tone="error"
                  >
                    {{ selectionError }}
                  </Notice>
                </div>

                <slot
                  name="default"
                  :public-key="selectedKey"
                  :fingerprint="selectedFingerprint"
                  :command="command"
                  :disabled="isBusy"
                  :loading="loading"
                />

                <div
                  v-if="selectedKey"
                  data-slot="key"
                  class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2 border-t border-border pt-4"
                >
                  <slot
                    name="key"
                    :public-key="selectedKey"
                    :fingerprint="selectedKey.fingerprint"
                  >
                    <dl
                      class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2 text-xs"
                    >
                      <div data-slot="key-fingerprint" class="min-w-0">
                        <Text as="dt" variant="muted" class="font-medium"
                          >Primary fingerprint</Text
                        >
                        <Text
                          as="dd"
                          class="mt-0.5 flex min-w-0 items-start gap-2"
                        >
                          <Text
                            variant="inlineCode"
                            class="min-w-0 flex-1 break-all"
                            >{{ fullFingerprint }}</Text
                          >
                          <CopyBtn
                            :value="fullFingerprint"
                            label="复制完整 fingerprint"
                            :disabled="isBusy"
                          />
                        </Text>
                      </div>
                    </dl>
                    <Disclosure
                      data-slot="key-armored"
                      summary="查看 Armored 公钥"
                    >
                      <CodeBlock
                        :value="selectedKey.armoredKey"
                        copy-label="复制 Armored public key"
                        max-height="12rem"
                      />
                    </Disclosure>
                  </slot>
                </div>
              </div>

              <div
                v-else-if="item.id === 'sign'"
                data-slot="step-command"
                class="grid min-w-0 grid-cols-[minmax(0,1fr)] content-start gap-5"
              >
                <div
                  class="grid min-w-0 grid-cols-[minmax(0,1fr)] items-start gap-5 lg:grid-cols-2 lg:gap-6"
                >
                  <section
                    class="grid min-w-0 content-start gap-2"
                    :aria-labelledby="messageWorkspaceLabelId"
                  >
                    <h3
                      :id="messageWorkspaceLabelId"
                      :class="workspaceLabelClass"
                    >
                      待签名内容
                    </h3>
                    <div data-slot="message" class="min-w-0">
                      <div data-slot="message-text" class="min-w-0">
                        <CodeBlock
                          :value="message || '（空）'"
                          :copy="Boolean(message)"
                          copy-label="复制 签名内容"
                          :max-height="messageMaxHeight"
                        />
                      </div>
                      <Text
                        v-if="message.length === 0"
                        variant="muted"
                        class="mt-1.5"
                      >
                        内容为空，无法生成签名命令。
                      </Text>
                    </div>
                  </section>

                  <section
                    class="grid min-w-0 content-start gap-2"
                    :aria-labelledby="commandWorkspaceLabelId"
                  >
                    <h3
                      :id="commandWorkspaceLabelId"
                      :class="workspaceLabelClass"
                    >
                      签名命令
                    </h3>
                    <div data-slot="command" class="min-w-0">
                      <div
                        data-slot="command-tabs"
                        role="tablist"
                        aria-label="签名命令 Shell"
                        class="grid min-w-0 grid-cols-2 border-b border-border"
                      >
                        <button
                          v-for="(tab, index) in shellTabs"
                          :id="tabId(tab.shell)"
                          :key="tab.shell"
                          :ref="(element) => setTabRef(index, element)"
                          type="button"
                          role="tab"
                          :aria-selected="activeShell === tab.shell"
                          :tabindex="activeShell === tab.shell ? 0 : -1"
                          class="-mb-px inline-flex min-h-8 w-full min-w-0 items-center justify-center border-b-2 px-2 py-1 text-center text-xs outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/50"
                          :class="
                            activeShell === tab.shell
                              ? 'border-foreground font-medium text-foreground'
                              : 'border-transparent text-muted-foreground hover:text-foreground'
                          "
                          @click="selectShell(tab.shell)"
                          @keydown="onTabKeydown($event, index)"
                        >
                          {{ tab.label }}
                        </button>
                      </div>

                      <div
                        data-slot="command-panel"
                        role="tabpanel"
                        :aria-labelledby="tabId(activeShell)"
                        tabindex="0"
                        class="mt-2 min-w-0 outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
                      >
                        <slot name="command" :command="command">
                          <div
                            v-if="command"
                            data-slot="command-text"
                            class="min-w-0"
                          >
                            <CodeBlock
                              :value="command"
                              copy-label="复制 签名命令"
                              :max-height="commandMaxHeight"
                            />
                          </div>
                          <Text v-else variant="muted"
                            >填写签名内容并选择有效公钥后生成命令。</Text
                          >
                        </slot>
                      </div>
                    </div>
                  </section>
                </div>

                <Text variant="muted">
                  <span class="font-medium text-foreground">命令安全：</span>
                  页面不会执行命令；请复制后在受信任的本地终端运行，生成
                  detached armor 签名。
                </Text>
                <div class="flex justify-start">
                  <Button
                    data-slot="continue"
                    type="button"
                    :disabled="isBusy || item.disabled"
                    class="w-full sm:w-auto"
                    @click="continueStep"
                  >
                    继续提交签名
                  </Button>
                </div>
              </div>

              <div
                v-else
                data-slot="step-signature"
                class="grid min-w-0 grid-cols-[minmax(0,1fr)] content-start gap-4"
              >
                <div class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2">
                  <label :for="signatureId" :class="fieldLabelClass"
                    >Armored 签名</label
                  >
                  <Text :id="signatureHintId" variant="muted">
                    粘贴
                    <Text variant="inlineCode" class="break-all"
                      >-----BEGIN PGP SIGNATURE-----</Text
                    >
                    开头的完整文本。
                  </Text>
                  <div data-slot="signature" class="min-w-0">
                    <Textarea
                      :id="signatureId"
                      v-model="signature"
                      :name="`${name}-signature`"
                      :disabled="isBusy"
                      :aria-describedby="
                        submitError
                          ? `${signatureHintId} ${errorId}`
                          : signatureHintId
                      "
                      :aria-invalid="submitError ? 'true' : undefined"
                      :rows="isPage ? 6 : 7"
                      required
                      spellcheck="false"
                      autocomplete="off"
                      class="field-sizing-auto max-w-full"
                    />
                  </div>
                </div>

                <AuthError :id="errorId" :message="submitError">
                  <template v-if="$slots.error" #default="{ message }">
                    <slot name="error" :message="message" />
                  </template>
                </AuthError>

                <div data-slot="actions" :class="actionsClass">
                  <slot
                    name="actions"
                    :disabled="isBusy || !command"
                    :loading="loading"
                  >
                    <Button
                      data-slot="submit"
                      type="submit"
                      :disabled="isBusy || !command"
                      class="w-full min-w-32 sm:w-auto"
                    >
                      <slot
                        name="button"
                        :disabled="isBusy || !command"
                        :loading="loading"
                      >
                        {{ loading ? loadingLabel : submitLabel }}
                      </slot>
                    </Button>
                  </slot>
                </div>
              </div>
            </template>
          </Stepper>
        </form>

        <div
          v-if="$slots['page-aside']"
          data-slot="page-aside"
          class="mt-5 min-w-0"
        >
          <slot name="page-aside" />
        </div>
      </div>
    </component>
  </div>
</template>
